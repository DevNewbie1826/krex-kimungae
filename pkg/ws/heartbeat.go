package ws

import (
	"errors"
	"time"

	"github.com/lxzan/gws"
)

func (c *BaseWsClient) updateHeartbeat() {
	c.lastHeartbeat.Store(GetNow())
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
