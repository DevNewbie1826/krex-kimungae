package ws

import (
	"github.com/lxzan/gws"
)

func (c *BaseWsClient) Subscribe(payload []byte) error {
	// Serialize the whole operation: without it, call A could register and
	// pause, call B could see the existing entry, enqueue successfully and
	// return nil, and A's rollback (on a failed send) would remove B's
	// successful subscription. rememberSubscription/forgetSubscription keep
	// using subscriptionMu internally; subscribeMu is held by the caller.
	c.subscribeMu.Lock()
	defer c.subscribeMu.Unlock()

	// Register before enqueueing so a successful Subscribe is always visible
	// to a replay snapshot taken after the send; otherwise a disconnect
	// between Send and registration would lose the subscription forever.
	added := c.rememberSubscription(payload)
	if err := c.Send(payload); err != nil {
		if added {
			c.forgetSubscription(payload)
		}
		return err
	}
	return nil
}

func (c *BaseWsClient) Unsubscribe(payload []byte) bool {
	return c.forgetSubscription(payload)
}

func (c *BaseWsClient) rememberSubscription(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	key := string(payload)

	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	if _, exists := c.subscriptionSet[key]; exists {
		return false
	}

	clone := append([]byte(nil), payload...)
	c.subscriptions = append(c.subscriptions, clone)
	c.subscriptionSet[key] = struct{}{}
	return true
}

// forgetSubscription removes a previously registered subscription and reports
// whether the payload was present. It is shared by Unsubscribe and by
// Subscribe's rollback when the send fails.
func (c *BaseWsClient) forgetSubscription(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	key := string(payload)

	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	if _, exists := c.subscriptionSet[key]; !exists {
		return false
	}

	delete(c.subscriptionSet, key)
	for i, current := range c.subscriptions {
		if string(current) == key {
			c.subscriptions = append(c.subscriptions[:i], c.subscriptions[i+1:]...)
			break
		}
	}

	return true
}

func (c *BaseWsClient) replaySubscriptions() error {
	subs := c.snapshotSubscriptions()
	for _, stored := range subs {
		payload, ok := c.transformReplayPayload(stored)
		if !ok {
			continue
		}
		if err := c.enqueueSend(gws.OpcodeText, payload); err != nil {
			return err
		}
	}

	return nil
}

// transformReplayPayload runs the configured replay hook and reports whether
// the payload may be replayed. A rejected payload must not be replayed with
// stale bytes; the hook's error goes to the error reporter.
func (c *BaseWsClient) transformReplayPayload(stored []byte) ([]byte, bool) {
	transform := c.currentReplayTransform()
	if transform == nil {
		return stored, true
	}

	regenerated, err := transform(stored)
	if err != nil {
		c.reportError(err)
		return nil, false
	}
	if len(regenerated) == 0 {
		return nil, false
	}

	return regenerated, true
}

func (c *BaseWsClient) snapshotSubscriptions() [][]byte {
	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	out := make([][]byte, 0, len(c.subscriptions))
	for _, payload := range c.subscriptions {
		out = append(out, append([]byte(nil), payload...))
	}

	return out
}
