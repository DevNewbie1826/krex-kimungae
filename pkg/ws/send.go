package ws

import (
	"github.com/lxzan/gws"
)

type queuedMessage struct {
	opcode  gws.Opcode
	payload []byte
}

// Outside the RFC opcode range; consumed by the writer, never sent on the wire.
const replaySubscriptionsOpcode gws.Opcode = 0xff

func (c *BaseWsClient) Send(payload []byte) error {
	return c.enqueueSend(gws.OpcodeText, payload)
}

func (c *BaseWsClient) enqueueSend(opcode gws.Opcode, payload []byte) error {
	if c.ctx.Err() != nil {
		return ErrStopped
	}
	c.stateMu.Lock()
	gen := c.connGen.Load()
	connected := c.isConnected.Load() && c.conn != nil
	c.stateMu.Unlock()
	if !connected {
		return ErrClosed
	}

	msg := queuedMessage{opcode: opcode}
	if len(payload) > 0 {
		msg.payload = append([]byte(nil), payload...)
	}

	// sendMu serializes the send against closeSendQueue: a producer that
	// passed the fast-path checks above can be paused and resume after the
	// shutdown drain. Without the closed flag it would enqueue a cloned
	// payload into a queue no consumer is left to release.
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	if c.sendClosed {
		return ErrStopped
	}
	// A producer paused while copying must not join a replacement connection.
	if c.connGen.Load() != gen || !c.isConnected.Load() {
		return ErrClosed
	}

	select {
	case c.sendQueue <- msg:
		return nil
	default:
		return ErrSendQueueFull
	}
}

// closeSendQueue drains and closes the send queue exactly once, under sendMu,
// so no producer can enqueue after the shutdown drain has run. The writer
// loop observes the closed channel and exits; it never closes the queue
// itself.
func (c *BaseWsClient) closeSendQueue() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	if c.sendClosed {
		return
	}

	for {
		select {
		case _, ok := <-c.sendQueue:
			if !ok {
				return
			}
		default:
			c.sendClosed = true
			close(c.sendQueue)
			return
		}
	}
}

// drainSendQueue releases every queued send payload. It is the writer's
// best-effort cleanup on cancellation; the authoritative terminal teardown is
// closeSendQueue, which drains and closes the queue under sendMu. The drain
// observes the channel's closed state via the comma-ok form: closeSendQueue
// may already have closed sendQueue by the time the writer drains on
// cancellation, and a receive on a closed channel is always ready, so without
// the ok guard the default branch would never fire and the loop would spin on
// the zero value forever.
func (c *BaseWsClient) drainSendQueue() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	for {
		select {
		case _, ok := <-c.sendQueue:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (c *BaseWsClient) runWriterLoop() {
	for {
		// Bind the receive to its connection before waiting. Replacing the
		// queue closes this channel and wakes an idle writer to take a snapshot.
		c.stateMu.Lock()
		queue, conn := c.sendQueue, c.conn
		c.stateMu.Unlock()

		select {
		case msg, ok := <-queue:
			if !ok {
				if c.ctx.Err() != nil {
					return
				}
				continue
			}

			switch msg.opcode {
			case replaySubscriptionsOpcode:
				// Replay is one queue operation, so every subscription precedes
				// ordinary sends even when the snapshot exceeds queue capacity.
				subs := c.snapshotSubscriptions()
				outcome := replayOutcome{total: len(subs)}
				var transformErrs []error
				for _, stored := range subs {
					payload, ok, err := c.transformReplayPayload(stored)
					if err != nil {
						transformErrs = append(transformErrs, err)
					}
					if !ok {
						outcome.rejected++
						continue
					}
					if !c.isSubscriptionActive(stored) {
						continue
					}
					if !c.writeQueuedMessage(conn, queuedMessage{opcode: gws.OpcodeText, payload: payload}) {
						break
					}
				}
				if outcome.allRejected() {
					// Keep the subscriptions pending before invoking callbacks so
					// they are retried instead of silently dropped.
					c.rearmReplayIfLive(conn)
					transformErrs = append(transformErrs, replayAllRejectedError(outcome))
				}
				// The writer holds no internal locks while reporting.
				for _, transformErr := range transformErrs {
					c.reportError(transformErr)
				}
			default:
				c.writeQueuedMessage(conn, msg)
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

func (c *BaseWsClient) dropQueuedMessage(msg queuedMessage) {
	if msg.opcode == gws.OpcodeText || msg.opcode == gws.OpcodeBinary {
		c.reportError(ErrClosed)
	}
}

func (c *BaseWsClient) writeQueuedMessage(conn *gws.Conn, msg queuedMessage) bool {
	if conn == nil || c.currentConn() != conn || !c.isConnected.Load() {
		c.dropQueuedMessage(msg)
		return false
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
		return false
	}
	return true
}
