package ws

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func TestMonitorRetriesReplayUntilQueuePressureClears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		replayErrors := make(chan error, 1)
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
			replayErrors <- err
		}))
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.conn = new(gws.Conn)
		client.isConnected.Store(true)
		payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
		client.rememberSubscription(payload)
		for i := 0; i < cap(client.sendQueue); i++ {
			client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("occupied")}
		}
		client.replayPending.Store(true)
		go client.monitorConnection()

		select {
		case err := <-replayErrors:
			if !errors.Is(err, ErrSendQueueFull) {
				t.Fatalf("replay error = %v, want %v", err, ErrSendQueueFull)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("monitor did not attempt replay against the full queue")
		}
		synctest.Wait()
		if !client.replayPending.Load() {
			t.Fatal("replayPending must remain true while replay is failing")
		}

		// Drain the original messages; the next receive awaits the replay itself.
		for i := 0; i < cap(client.sendQueue); i++ {
			<-client.sendQueue
		}
		select {
		case msg := <-client.sendQueue:
			if msg.opcode != gws.OpcodeText || string(msg.payload) != string(payload) {
				t.Fatalf("replay message = %+v, want text %s", msg, payload)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("replayed subscription payload was not enqueued")
		}
		// Receiving the payload precedes the monitor's flag clear. Quiescence
		// proves the entire replay cycle completed before checking the flag.
		synctest.Wait()
		if client.replayPending.Load() {
			t.Fatal("replayPending must clear after successful replay")
		}
	})
}

// A disconnect before generation capture leaves a matching generation but no
// live connection. Exercise the production clear predicate in both states.
func TestMonitorPreservesReplayPendingWhenDisconnectedDuringReplay(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	// Live connection with a pending replay, as at the top of a monitor cycle.
	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.reconnectEnabled.Store(true)
	client.replayPending.Store(true)

	// The peer closes between the monitor's connected-check and its replayGen
	// capture: the connection is torn down, the generation bumps, and
	// replayPending is re-armed for the reconnect.
	client.transitionDisconnected(nil)
	if client.isConnected.Load() {
		t.Fatal("transitionDisconnected must mark the client disconnected")
	}
	if client.currentConn() != nil {
		t.Fatal("transitionDisconnected must clear the connection")
	}
	if !client.replayPending.Load() {
		t.Fatal("replayPending must be re-armed by the recoverable disconnect")
	}

	// The monitor now captures the post-disconnect generation and its replay
	// enqueues complete; the post-replay clear must NOT fire because the
	// connection is no longer live.
	replayGen := client.connGen.Load()
	client.clearReplayPendingIfLive(replayGen)

	if !client.replayPending.Load() {
		t.Fatal("replayPending must remain true after the post-replay clear when the connection is no longer live: the reconnected monitor would otherwise never replay the subscriptions")
	}

	// Part 2: live connection with a matching generation — the clear must still
	// fire so a healthy replay does not leave the flag set forever.
	live := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := live.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	live.stateMu.Lock()
	live.conn = new(gws.Conn)
	live.stateMu.Unlock()
	live.isConnected.Store(true)
	live.reconnectEnabled.Store(true)
	live.replayPending.Store(true)

	live.clearReplayPendingIfLive(live.connGen.Load())

	if live.replayPending.Load() {
		t.Fatal("replayPending must clear when the replay ran on the still-live connection with an unchanged generation")
	}
}
