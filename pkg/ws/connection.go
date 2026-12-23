package ws

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/lxzan/gws"
)

func (c *BaseWsClient) requestHeader() http.Header {
	if c.headerFunc == nil {
		return nil
	}
	return c.headerFunc()
}

func (c *BaseWsClient) Connect() error {
	_, _, err := c.connectWithOptionDeadline(context.Background())
	return err
}

func (c *BaseWsClient) ConnectContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	_, _, err := c.connectWithOptionDeadline(ctx)
	return err
}

// A zero generation means this call reused an existing connection.
func (c *BaseWsClient) connectWithOptionDeadline(ctx context.Context) (uint64, time.Time, error) {
	if c.ctx.Err() != nil {
		return 0, time.Time{}, c.ctx.Err()
	}
	if ctx != nil && ctx.Err() != nil {
		return 0, time.Time{}, ctx.Err()
	}

	var dropped []queuedMessage
	var staleConn *gws.Conn
	var reportErr error
	// Callbacks may send or disconnect; run them after connectMu is released.
	defer func() {
		if staleConn != nil {
			c.closeConn(staleConn)
		}
		for _, msg := range dropped {
			c.dropQueuedMessage(msg)
		}
		if reportErr != nil {
			c.reportError(reportErr)
		}
	}()

	c.connectMu.Lock()
	defer c.connectMu.Unlock()

	if c.ctx.Err() != nil {
		return 0, time.Time{}, c.ctx.Err()
	}
	if ctx != nil && ctx.Err() != nil {
		return 0, time.Time{}, ctx.Err()
	}

	if c.isConnected.Load() {
		return 0, time.Time{}, nil
	}

	// Generation of the connection this attempt will install. Any disconnect
	// (which bumps the generation) or context cancellation while dialing
	// invalidates the attempt so a connection is never installed after
	// Disconnect has won.
	gen := c.connGen.Load()

	deadline, hasDeadline := contextDeadline(ctx)
	if hasDeadline {
		if err := connectContextError(ctx, deadline, true); err != nil {
			return 0, time.Time{}, err
		}
	}

	c.monitorOnce.Do(func() {
		go c.monitorConnection()
	})

	newClient := c.newClientFunc
	if newClient == nil {
		newClient = gws.NewClient
	}

	clientOption := &gws.ClientOption{
		Addr:              c.publicUrl,
		ParallelEnabled:   false,
		ReadBufferSize:    32 * 1024,
		WriteBufferSize:   32 * 1024,
		CheckUtf8Enabled:  false,
		PermessageDeflate: gws.PermessageDeflate{Enabled: c.compression},
		RequestHeader:     c.requestHeader(),
	}

	if c.clientOptionMutator != nil {
		if clientOption.RequestHeader == nil {
			clientOption.RequestHeader = http.Header{}
		}
		c.clientOptionMutator(clientOption)
	}

	var (
		cancelWatcher *connectCancelWatcher
		deadlineState *deadlineConnState
	)
	if ctx != nil && ctx.Done() != nil {
		cancelWatcher = newConnectCancelWatcher(ctx)
		defer cancelWatcher.stopWatching()
	}
	if hasDeadline {
		if err := connectContextError(ctx, deadline, true); err != nil {
			return 0, time.Time{}, err
		}
		deadlineState = applyDeadlineBoundOption(clientOption, deadline, ctx, cancelWatcher)
		if deadlineState == nil {
			if err := connectContextError(ctx, deadline, true); err != nil {
				return 0, time.Time{}, err
			}
			return 0, time.Time{}, context.DeadlineExceeded
		}
	} else if cancelWatcher != nil {
		applyCancelableOption(clientOption, ctx, cancelWatcher)
	}

	conn, _, err := newClient(&eventWrapper{c: c}, clientOption)
	if cancelWatcher != nil {
		cancelWatcher.stopWatching()
	}
	if deadlineState != nil {
		deadlineState.disable()
	}

	if err != nil {
		if ctxErr := connectContextError(ctx, deadline, hasDeadline); ctxErr != nil {
			err = ctxErr
		}
		reportErr = err
		return 0, time.Time{}, err
	}

	// The dial finished, but the client or call context may have been canceled
	// (or the generation bumped by a disconnect) while it was in flight.
	// Installing the connection then would resurrect a dead client and leave
	// the fresh socket with no owner to close it, so close it here instead.
	c.replayMu.Lock()
	c.sendMu.Lock()
	c.stateMu.Lock()
	ctxErr := connectContextError(ctx, deadline, hasDeadline)
	if c.ctx.Err() != nil || ctxErr != nil || c.connGen.Load() != gen {
		c.stateMu.Unlock()
		c.sendMu.Unlock()
		c.replayMu.Unlock()
		staleConn = conn
		if c.ctx.Err() != nil {
			return 0, time.Time{}, c.ctx.Err()
		}
		if ctxErr != nil {
			return 0, time.Time{}, ctxErr
		}
		return 0, time.Time{}, ErrClosed
	}

	// Queue identity is the connection generation without changing any struct
	// layout. The old writer can still own one frame, but only its old socket.
	for len(c.sendQueue) > 0 {
		select {
		case msg := <-c.sendQueue:
			dropped = append(dropped, msg)
		default:
		}
	}
	close(c.sendQueue)
	c.sendQueue = make(chan queuedMessage, cap(c.sendQueue))
	if c.replayPending.Swap(false) {
		c.sendQueue <- queuedMessage{opcode: replaySubscriptionsOpcode}
	}
	c.conn = conn
	installedGen := c.connGen.Add(1)
	installedAt := time.Now()
	// Publish the connected state inside the same critical section that
	// installs the connection: a Disconnect that wins the race (cancel +
	// takeConn) runs under stateMu too, so once this section completes the
	// connection is either installed and visible, or the attempt lost and the
	// conn was closed above. Publishing outside the lock left a window where
	// a Disconnect landing between the guard and these stores was undone by
	// the stores, resurrecting isConnected/reconnectEnabled on a dead client.
	// A fresh connection must never expose the previous heartbeat to ping.
	c.updateHeartbeat()
	c.isConnected.Store(true)
	c.reconnectEnabled.Store(true)
	c.stateMu.Unlock()
	c.sendMu.Unlock()
	c.replayMu.Unlock()

	c.eventLoopOnce.Do(func() {
		go c.runEventLoop()
	})
	c.pingOnce.Do(func() {
		go c.ping()
	})
	c.writerOnce.Do(func() {
		go c.runWriterLoop()
	})

	go conn.ReadLoop()

	return installedGen, installedAt, nil
}

func (c *BaseWsClient) Disconnect() error {
	c.reconnectEnabled.Store(false)
	c.replayMu.Lock()
	c.replayPending.Store(false)
	c.replayMu.Unlock()

	// Cancel first so OnMessage producers stop enqueueing, then release the
	// client's clock reference exactly once and tear down the connection.
	// Closing the event queue here is safe without joining the read loop:
	// every production producer routes through enqueueEvent, which guards the
	// send on eventClosed under eventMu, and the queue is closed exactly once
	// via eventQueueCloseOnce. It must not wait on the read loop anyway — gws
	// invokes OnClose/OnMessage/OnPing on the read-loop goroutine, so a
	// callback calling Disconnect would deadlock joining that same goroutine.
	c.cancel()
	c.stopClockOnce.Do(StopGlobalClock)
	c.transitionDisconnected(nil)
	c.closeSendQueue()
	c.closeEventQueue()

	return nil
}

func (c *BaseWsClient) currentConn() *gws.Conn {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	return c.conn
}

func (c *BaseWsClient) transitionDisconnected(closedConn *gws.Conn) {
	// replayMu makes the generation bump (inside takeConn), the replayPending
	// set, and the reconnect signal atomic with the monitor's replay
	// check/clear, so a disconnect landing during replay is never overwritten
	// by the monitor's Store(false).
	c.replayMu.Lock()
	conn := c.takeConn(closedConn)
	if conn != nil && c.reconnectEnabled.Load() && c.ctx.Err() == nil {
		c.replayPending.Store(true)
		c.signalReconnect()
	}
	c.replayMu.Unlock()

	c.closeConn(conn)
}

func (c *BaseWsClient) takeConn(closedConn *gws.Conn) *gws.Conn {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	if closedConn != nil && c.conn != closedConn {
		return nil
	}

	conn := c.conn
	c.conn = nil
	c.isConnected.Store(false)
	c.connGen.Add(1)

	return conn
}

var closeConnTimeout = 1 * time.Second

func (c *BaseWsClient) closeConn(conn *gws.Conn) {
	if conn == nil {
		return
	}

	netConn := conn.NetConn()
	if netConn == nil {
		return
	}

	watchdog := time.AfterFunc(closeConnTimeout, func() {
		_ = netConn.Close()
	})
	if err := conn.WriteClose(1000, nil); err != nil && !errors.Is(err, gws.ErrConnClosed) {
		c.reportError(err)
	}
	watchdog.Stop()
	_ = netConn.Close()
}
