package ws

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/lxzan/gws"
)

// TestForgetSubscriptionClearsBackingArrayForAllRemoved reproduces issue #13:
// forgetting every subscription must not leave stale payload references in the
// backing array of client.subscriptions.
func TestForgetSubscriptionClearsBackingArrayForAllRemoved(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	payloads := make([][]byte, 0, 8)
	for i := 0; i < 8; i++ {
		payload := []byte(fmt.Sprintf("sub-%d", i))
		payloads = append(payloads, payload)
		if !client.rememberSubscription(payload) {
			t.Fatalf("rememberSubscription(%q) = false, want true", payload)
		}
	}

	for _, payload := range payloads {
		if !client.forgetSubscription(payload) {
			t.Fatalf("forgetSubscription(%q) = false, want true", payload)
		}
	}

	if got := len(client.subscriptions); got != 0 {
		t.Fatalf("subscriptions len = %d, want 0", got)
	}
	if got := countNonNilSubscriptions(client.subscriptions[:cap(client.subscriptions)]); got != 0 {
		t.Fatalf("non-nil entries in backing array = %d, want 0", got)
	}
	if got := len(client.subscriptionSet); got != 0 {
		t.Fatalf("subscriptionSet len = %d, want 0", got)
	}

	readded := []byte("sub-0")
	if !client.rememberSubscription(readded) {
		t.Fatal("rememberSubscription after forgetting must return true")
	}
	got := client.snapshotSubscriptions()
	if len(got) != 1 || string(got[0]) != string(readded) {
		t.Fatalf("subscriptions after re-adding = %q, want [%q]", got, readded)
	}
}

func TestForgetSubscriptionPreservesOrderAndClearsVacatedSlot(t *testing.T) {
	payloads := [][]byte{
		[]byte("sub-0"),
		[]byte("sub-1"),
		[]byte("sub-2"),
		[]byte("sub-3"),
	}
	tests := []struct {
		name      string
		removeIdx int
		want      []string
	}{
		{name: "first", removeIdx: 0, want: []string{"sub-1", "sub-2", "sub-3"}},
		{name: "middle", removeIdx: 1, want: []string{"sub-0", "sub-2", "sub-3"}},
		{name: "last", removeIdx: 3, want: []string{"sub-0", "sub-1", "sub-2"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := NewBaseWsClient("ws://example.invalid")
			t.Cleanup(func() {
				if err := client.Disconnect(); err != nil {
					t.Errorf("cleanup Disconnect() error = %v", err)
				}
			})

			for _, payload := range payloads {
				if !client.rememberSubscription(payload) {
					t.Fatalf("rememberSubscription(%q) = false, want true", payload)
				}
			}

			removed := payloads[tc.removeIdx]
			if !client.forgetSubscription(removed) {
				t.Fatalf("forgetSubscription(%q) = false, want true", removed)
			}

			got := client.snapshotSubscriptions()
			if len(got) != len(tc.want) {
				t.Fatalf("subscription count = %d, want %d", len(got), len(tc.want))
			}
			for i, want := range tc.want {
				if string(got[i]) != want {
					t.Fatalf("subscription[%d] = %q, want %q", i, got[i], want)
				}
			}

			backing := client.subscriptions[:cap(client.subscriptions)]
			for i := len(client.subscriptions); i < len(backing); i++ {
				if backing[i] != nil {
					t.Fatalf("backing[%d] = %q, want nil", i, backing[i])
				}
			}

			if _, exists := client.subscriptionSet[string(removed)]; exists {
				t.Fatalf("subscriptionSet still contains %q", removed)
			}
			if !client.rememberSubscription(removed) {
				t.Fatalf("rememberSubscription(%q) after removal = false, want true", removed)
			}
			readded := client.snapshotSubscriptions()
			if last := readded[len(readded)-1]; string(last) != string(removed) {
				t.Fatalf("re-added subscription = %q, want %q at the end", last, removed)
			}
		})
	}
}

func TestUnsubscribeClearsBackingArrayReferences(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	large := bytes.Repeat([]byte("x"), 64<<10)
	payloads := make([][]byte, 4)
	for i := range payloads {
		payloads[i] = append([]byte(fmt.Sprintf("sub-%d:", i)), large...)
		if !client.rememberSubscription(payloads[i]) {
			t.Fatalf("rememberSubscription(payload %d) = false, want true", i)
		}
	}

	for i, payload := range payloads {
		if !client.Unsubscribe(payload) {
			t.Fatalf("Unsubscribe(payload %d) = false, want true", i)
		}
	}

	if got := len(client.subscriptions); got != 0 {
		t.Fatalf("subscriptions len = %d, want 0", got)
	}
	if got := countNonNilSubscriptions(client.subscriptions[:cap(client.subscriptions)]); got != 0 {
		t.Fatalf("non-nil entries in backing array = %d, want 0", got)
	}
	if got := len(client.subscriptionSet); got != 0 {
		t.Fatalf("subscriptionSet len = %d, want 0", got)
	}
}

func TestSubscribeRollbackClearsBackingArrayReferences(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	existing := [][]byte{[]byte("sub-0"), []byte("sub-1")}
	for _, payload := range existing {
		if !client.rememberSubscription(payload) {
			t.Fatalf("rememberSubscription(%q) = false, want true", payload)
		}
	}
	for i := 0; i < cap(client.sendQueue); i++ {
		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("occupied")}
	}

	payload := []byte("sub-rollback")
	if err := client.Subscribe(payload); !errors.Is(err, ErrSendQueueFull) {
		t.Fatalf("Subscribe() error = %v, want %v", err, ErrSendQueueFull)
	}
	if _, exists := client.subscriptionSet[string(payload)]; exists {
		t.Fatal("subscriptionSet still contains rolled-back payload")
	}

	got := client.snapshotSubscriptions()
	if len(got) != len(existing) {
		t.Fatalf("subscription count = %d, want %d", len(got), len(existing))
	}
	for i := range existing {
		if string(got[i]) != string(existing[i]) {
			t.Fatalf("subscription[%d] = %q, want %q", i, got[i], existing[i])
		}
	}

	backing := client.subscriptions[:cap(client.subscriptions)]
	for i := len(client.subscriptions); i < len(backing); i++ {
		if backing[i] != nil {
			t.Fatalf("backing[%d] = %q, want nil", i, backing[i])
		}
	}
}

func countNonNilSubscriptions(entries [][]byte) int {
	count := 0
	for _, entry := range entries {
		if entry != nil {
			count++
		}
	}
	return count
}
