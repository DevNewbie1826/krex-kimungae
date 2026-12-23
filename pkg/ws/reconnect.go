package ws

import (
	"context"
	"errors"
	"log"
	"math"
	"math/rand"
	"time"

	"github.com/lxzan/gws"
)

func (c *BaseWsClient) monitorConnection() {
	connectAttempt := 0
	replayAttempt := 0
	var connectedAt time.Time
	var connectedGen uint64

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
			connectedAt = time.Time{}
			continue
		}

		// A custom ping can block on the writer lock and stall its own timeout check.
		if conn := c.currentConn(); conn != nil && c.isConnected.Load() &&
			c.pingTimedOut(GetNow(), c.pingTimeoutDuration()+c.pingIntervalDuration()) {
			c.transitionDisconnected(conn)
			continue
		}

		c.stateMu.Lock()
		connected := c.isConnected.Load() && c.conn != nil
		currentGen := c.connGen.Load()
		observedAt := time.Now()
		c.stateMu.Unlock()

		if !connected {
			if !connectedAt.IsZero() {
				// Only the next disconnect of our own installation has a
				// known age. External replacements must recover immediately.
				if currentGen == connectedGen+1 && observedAt.Sub(connectedAt) < c.backoffBase {
					delay := c.reconnectDelay(connectAttempt)
					connectAttempt++
					if !c.waitReconnectDelay(delay) {
						return
					}
				} else {
					connectAttempt = 0
				}
				connectedAt = time.Time{}
			}

			gen, installedAt, err := c.connectWithOptionDeadline(context.Background())
			if err != nil {
				log.Println("WS monitorConnection: Connect() error:", err)

				delay := c.reconnectDelay(connectAttempt)
				connectAttempt++

				if !c.waitReconnectDelay(delay) {
					return
				}
				continue
			}

			connectedAt = installedAt
			connectedGen = gen
			if gen == 0 {
				// Connect reused a socket installed by another caller.
				connectAttempt = 0
			}
			replayAttempt = 0
		}

		if !c.replayPending.Load() {
			if !c.waitReconnectSignalOrDelay(c.reconnectDelay(0)) {
				return
			}
			continue
		}

		// Capture the connection generation before replaying: a disconnect
		// during replay bumps it and re-arms replayPending, so clearing the
		// flag unconditionally would overwrite that newer state and the
		// replacement connection would never replay the subscriptions. The
		// post-replay clear (clearReplayPendingIfLive) runs under replayMu,
		// atomically with the disconnect's bump-and-set, so a disconnect
		// during replay is always observed.
		// Installation may have transferred replay to the writer since the
		// earlier check. Do not enqueue a second replay behind fresh sends.
		c.replayMu.Lock()
		if !c.replayPending.Load() {
			c.replayMu.Unlock()
			continue
		}
		replayGen := c.connGen.Load()
		_, transformErrs, err := c.replaySubscriptionsWithOutcome()
		c.replayMu.Unlock()
		// Report replay transform errors after replayMu is released so an error
		// callback can call Disconnect without deadlocking.
		for _, transformErr := range transformErrs {
			c.reportError(transformErr)
		}
		if err != nil {
			if errors.Is(err, ErrStopped) {
				return
			}
			if !errors.Is(err, ErrClosed) {
				log.Println("WS monitorConnection: replaySubscriptions() error:", err)
			}
			c.reportError(err)

			delay := c.reconnectDelay(replayAttempt)
			replayAttempt++

			if !c.waitReconnectSignalOrDelay(delay) {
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
// generation alone is not enough — the monitor captures it after checking
// the connection,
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

// rearmReplayIfLive marks replay pending again when an all-rejected replay
// ran on the still-live replacement connection, waking the monitor to retry
// with its backoff. replayMu keeps the check and store atomic with
// transitionDisconnected and manual Disconnect, so a disconnect landing during
// the replay is not overwritten.
func (c *BaseWsClient) rearmReplayIfLive(conn *gws.Conn) {
	c.replayMu.Lock()
	defer c.replayMu.Unlock()

	if conn != nil && c.reconnectEnabled.Load() && c.ctx.Err() == nil &&
		c.isConnected.Load() && c.currentConn() == conn {
		c.replayPending.Store(true)
		c.signalReconnect()
	}
}

func (c *BaseWsClient) signalReconnect() {
	select {
	case c.reconnectSignal <- struct{}{}:
	default:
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

func (c *BaseWsClient) reconnectDelay(attempt int) time.Duration {
	base := c.backoffBase
	if base <= 0 {
		base = time.Second
	}

	factor := c.backoffFactor
	if factor < 1 {
		factor = 2
	}

	maxDelay := c.backoffMax
	if maxDelay <= 0 {
		maxDelay = 15 * time.Second
	}

	if base > maxDelay {
		base = maxDelay
	}

	jitter := c.backoffJitter
	if jitter < 0 {
		jitter = 0
	}

	if attempt < 0 {
		attempt = 0
	}

	delayFloat := float64(base)
	if attempt > 0 {
		delayFloat *= math.Pow(factor, float64(attempt))
	}

	delay := time.Duration(delayFloat)
	if delay > maxDelay {
		delay = maxDelay
	}

	random := rand.Float64
	if c.randFloat64 != nil {
		random = c.randFloat64
	}

	if jitter > 0 {
		multiplier := 1 + ((random()*2)-1)*jitter
		if multiplier < 0 {
			multiplier = 0
		}
		delay = time.Duration(float64(delay) * multiplier)
	}

	if delay > maxDelay {
		delay = maxDelay
	}
	if delay < base {
		delay = base
	}

	return delay
}
