package ws

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/lxzan/gws"
	"github.com/panjf2000/ants/v2"
)

func (c *BaseWsClient) monitorConnection() {
	connectAttempt := 0
	replayAttempt := 0

	for {
		if c.ctx.Err() != nil {
			return
		}

		if !c.reconnectEnabled.Load() {
			if !c.waitReconnectSignal() {
				return
			}
			connectAttempt = 0
			replayAttempt = 0
			continue
		}

		if !c.isConnected.Load() || c.currentConn() == nil {
			if err := c.Connect(); err != nil {
				log.Println("WS monitorConnection: Connect() error:", err)

				delay := c.reconnectDelay(connectAttempt)
				connectAttempt++

				if !c.waitReconnectDelay(delay) {
					return
				}
				continue
			}

			connectAttempt = 0
			replayAttempt = 0
		}

		if !c.replayPending.Load() {
			if !c.waitReconnectSignalOrDelay(c.reconnectDelay(0)) {
				return
			}
			connectAttempt = 0
			continue
		}

		// Capture the connection generation before replaying: a disconnect
		// during replay bumps it and re-arms replayPending, so clearing the
		// flag unconditionally would overwrite that newer state and the
		// replacement connection would never replay the subscriptions. The
		// post-replay clear (clearReplayPendingIfLive) runs under replayMu,
		// atomically with the disconnect's bump-and-set, so a disconnect
		// during replay is always observed.
		replayGen := c.connGen.Load()
		if err := c.replaySubscriptions(); err != nil {
			if errors.Is(err, ErrStopped) {
				return
			}
			if !errors.Is(err, ErrClosed) {
				log.Println("WS monitorConnection: replaySubscriptions() error:", err)
			}
			c.reportError(err)

			delay := c.reconnectDelay(replayAttempt)
			replayAttempt++

			if !c.waitReconnectDelay(delay) {
				return
			}
			continue
		}

		c.clearReplayPendingIfLive(replayGen)
		replayAttempt = 0
	}
}

// clearReplayPendingIfLive clears the replayPending flag only when the replay
// is known to have run on the live connection: the generation captured before
// the replay must still match AND the connection must still be connected. The
// generation alone is not enough — the monitor captures it outside replayMu,
// so a disconnect landing between the monitor's connected-check and that
// capture leaves the captured generation equal to the post-disconnect one. In
// that case the gen check alone would clear the flag, and the reconnected
// monitor would never replay the subscriptions onto the new connection.
// Requiring the connection to still be live (isConnected && conn != nil) makes
// the clear conditional on the SAME connection the replay ran on; if a
// disconnect already tore it down, replayPending stays set so the next monitor
// cycle replays onto the new live connection. replayMu is held so the
// check+clear is atomic with transitionDisconnected's generation bump +
// replayPending set (lock order replayMu → stateMu, same as
// transitionDisconnected).
func (c *BaseWsClient) clearReplayPendingIfLive(replayGen uint64) {
	c.replayMu.Lock()
	defer c.replayMu.Unlock()

	if c.connGen.Load() == replayGen && c.isConnected.Load() && c.currentConn() != nil {
		c.replayPending.Store(false)
	}
}

func (c *BaseWsClient) waitReconnectSignal() bool {
	select {
	case <-c.ctx.Done():
		return false
	case <-c.reconnectSignal:
		return true
	}
}

func (c *BaseWsClient) waitReconnectDelay(delay time.Duration) bool {
	if delay <= 0 {
		return true
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-c.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (c *BaseWsClient) waitReconnectSignalOrDelay(delay time.Duration) bool {
	if delay <= 0 {
		return c.waitReconnectSignal()
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-c.ctx.Done():
		return false
	case <-c.reconnectSignal:
		return true
	case <-timer.C:
		return true
	}
}

func (c *BaseWsClient) pingTimeoutDuration() time.Duration {
	if c.pingTimeout > 0 {
		return time.Duration(c.pingTimeout) * time.Second
	}

	interval := c.pingInterval
	if interval <= 0 {
		interval = 30
	}

	return time.Duration(interval*3) * time.Second
}

func (c *BaseWsClient) pingIntervalDuration() time.Duration {
	if c.pingInterval > 0 {
		return time.Duration(c.pingInterval) * time.Second
	}

	return 30 * time.Second
}

func (c *BaseWsClient) isHeartbeatTimedOut(now int64, timeout time.Duration) bool {
	if timeout <= 0 {
		return false
	}

	last := c.lastHeartbeat.Load()
	if last <= 0 || now <= 0 {
		return false
	}

	return time.Duration(now-last) > timeout
}

func (c *BaseWsClient) ping() {
	pingTicker := time.NewTicker(c.pingIntervalDuration())
	defer pingTicker.Stop()

	heartbeatTimeout := c.pingTimeoutDuration()

	for {
		select {
		case <-pingTicker.C:
			if !c.isConnected.Load() {
				continue
			}

			conn := c.currentConn()
			if conn == nil {
				continue
			}

			if c.isHeartbeatTimedOut(GetNow(), heartbeatTimeout) {
				c.transitionDisconnected(conn)
				continue
			}

			if c.pingFunc != nil {
				if err := c.pingFunc(conn); err != nil {
					c.reportError(err)
					c.transitionDisconnected(conn)
					continue
				}
			}
			if err := c.enqueueSend(gws.OpcodePing, nil); err != nil {
				c.reportError(err)
				if errors.Is(err, ErrStopped) {
					return
				}
				c.transitionDisconnected(conn)
			}

		case <-c.ctx.Done():
			return
		}
	}
}

func (c *BaseWsClient) runWriterLoop() {
	for {
		select {
		case msg, ok := <-c.sendQueue:
			if !ok {
				return
			}

			conn := c.currentConn()
			if conn == nil || !c.isConnected.Load() {
				if msg.opcode == gws.OpcodeText || msg.opcode == gws.OpcodeBinary {
					c.reportError(ErrClosed)
				}
				continue
			}

			writeMessage := c.writeMessageFunc
			if writeMessage == nil {
				writeMessage = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
					return conn.WriteMessage(opcode, payload)
				}
			}

			if err := writeMessage(conn, msg.opcode, msg.payload); err != nil {
				c.reportError(err)
				c.transitionDisconnected(conn)
			}

		case <-c.ctx.Done():
			// Terminal shutdown: best-effort release of any payloads still
			// queued. closeSendQueue (called from Disconnect under sendMu)
			// performs the authoritative drain and closes the channel; the
			// writer never closes it itself.
			c.drainSendQueue()
			return
		}
	}
}

func (c *BaseWsClient) runEventLoop() {
	pool, err := ants.NewPoolWithFunc(c.workerNum, c.handleEvent)
	if err != nil {
		c.reportError(err)
		c.runEventLoopInline()
		return
	}
	defer pool.Release()

	for event := range c.eventQueue {
		if err := pool.Invoke(event); err != nil {
			c.reportError(err)
			event.Release()
		}
	}
}

func (c *BaseWsClient) runEventLoopInline() {
	for event := range c.eventQueue {
		c.handleEvent(event)
	}
}

func (c *BaseWsClient) handleEvent(i any) {
	ev, ok := i.(*WrappedEvent)
	if !ok || ev == nil {
		return
	}

	defer ev.Release()
	defer func() {
		if r := recover(); r != nil {
			c.reportError(fmt.Errorf("ws handler panic: %v", r))
		}
	}()

	if c.handlerFunc != nil {
		c.handlerFunc(ev)
	}
}
