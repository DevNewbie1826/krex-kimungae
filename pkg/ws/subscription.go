package ws

import (
	"errors"
	"fmt"

	"github.com/lxzan/gws"
)

var errReplayAllRejected = errors.New("ws replay rejected all subscriptions")

type replayOutcome struct {
	total    int
	rejected int
}

func (o replayOutcome) allRejected() bool {
	return o.total > 0 && o.rejected == o.total
}

func replayAllRejectedError(outcome replayOutcome) error {
	return fmt.Errorf("%w: %d", errReplayAllRejected, outcome.total)
}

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

// Unsubscribe removes the remembered subscription and reports whether it was
// present. A frame already being sent or already queued may still go out.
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
			// Clear the vacated slot so the backing array does not retain the payload.
			copy(c.subscriptions[i:], c.subscriptions[i+1:])
			c.subscriptions[len(c.subscriptions)-1] = nil
			c.subscriptions = c.subscriptions[:len(c.subscriptions)-1]
			break
		}
	}

	return true
}

// replaySubscriptions replays stored subscriptions and reports transform
// errors through the error reporter. It preserves the historical nil return for
// an all-rejected replay while still reporting the summary error; the monitor
// uses replaySubscriptionsWithOutcome so it can retain replayPending and back
// off.
func (c *BaseWsClient) replaySubscriptions() error {
	outcome, transformErrs, err := c.replaySubscriptionsWithOutcome()
	for _, transformErr := range transformErrs {
		c.reportError(transformErr)
	}
	if err != nil {
		if outcome.allRejected() {
			c.reportError(err)
			return nil
		}
		return err
	}
	return nil
}

// replaySubscriptionsWithOutcome performs a monitor replay and returns the
// transform errors instead of reporting them, so callers holding replayMu can
// invoke error callbacks after unlocking. When every stored payload is
// rejected, it returns a summary error so the replay is not considered done.
func (c *BaseWsClient) replaySubscriptionsWithOutcome() (replayOutcome, []error, error) {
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
		if err := c.enqueueSend(gws.OpcodeText, payload); err != nil {
			return outcome, transformErrs, err
		}
	}
	if outcome.allRejected() {
		return outcome, transformErrs, replayAllRejectedError(outcome)
	}
	return outcome, transformErrs, nil
}

// isSubscriptionActive reports whether payload is still remembered for replay.
// Callers check it after the replay transform so a subscription unsubscribed
// during the transform is skipped instead of sent.
func (c *BaseWsClient) isSubscriptionActive(payload []byte) bool {
	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	_, active := c.subscriptionSet[string(payload)]
	return active
}

// transformReplayPayload runs the configured replay hook and reports whether
// the payload may be replayed. A rejected payload must not be replayed with
// stale bytes. The hook's error is returned to the caller so it can be
// reported without holding internal locks.
func (c *BaseWsClient) transformReplayPayload(stored []byte) ([]byte, bool, error) {
	transform := c.currentReplayTransform()
	if transform == nil {
		return stored, true, nil
	}

	regenerated, err := transform(stored)
	if err != nil {
		return nil, false, err
	}
	if len(regenerated) == 0 {
		return nil, false, nil
	}

	return regenerated, true, nil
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
