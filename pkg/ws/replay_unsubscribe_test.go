package ws

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func newReplayTestClient(t *testing.T, options ...Option) *BaseWsClient {
	t.Helper()

	client := NewBaseWsClient("ws://example.invalid", options...)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	return client
}

// TestReplayUnsubscribeDuringTransformSkipsEnqueue reproduces the issue #12
// scenario: the replay transform forgets the subscription it is regenerating,
// so the snapshot entry must not be enqueued after Unsubscribe returned true.
func TestReplayUnsubscribeDuringTransformSkipsEnqueue(t *testing.T) {
	client := newReplayTestClient(t)

	payload := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"]}`)
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	<-client.sendQueue

	forgotten := false
	client.SetReplayTransform(func(p []byte) ([]byte, error) {
		forgotten = client.Unsubscribe(p)
		return p, nil
	})

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if !forgotten {
		t.Fatal("Unsubscribe() during the replay transform must return true")
	}
	if got := len(client.sendQueue); got != 0 {
		msg := <-client.sendQueue
		t.Fatalf("Unsubscribe returned true during replay, yet frame was enqueued: %s", msg.payload)
	}
	if got := len(client.snapshotSubscriptions()); got != 0 {
		t.Fatalf("subscription count = %d, want 0 after unsubscribe", got)
	}
}

// TestWriterReplayUnsubscribeDuringTransformSkipsWrite covers the writer's
// replay path: a subscription forgotten in the transform hook must not be
// written to the connection.
func TestWriterReplayUnsubscribeDuringTransformSkipsWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writes := make(chan queuedMessage, 4)
		client := newReplayTestClient(t)
		client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
			msg := queuedMessage{opcode: opcode}
			if len(payload) > 0 {
				msg.payload = append([]byte(nil), payload...)
			}
			writes <- msg
			return nil
		}

		payload := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"]}`)
		if !client.rememberSubscription(payload) {
			t.Fatal("rememberSubscription() must report a new subscription")
		}

		forgotten := false
		client.SetReplayTransform(func(p []byte) ([]byte, error) {
			forgotten = client.Unsubscribe(p)
			return p, nil
		})

		go client.runWriterLoop()
		client.sendQueue <- queuedMessage{opcode: replaySubscriptionsOpcode}
		synctest.Wait()

		if !forgotten {
			t.Fatal("Unsubscribe() during the writer replay transform must return true")
		}
		select {
		case msg := <-writes:
			t.Fatalf("Unsubscribe returned true during writer replay, yet frame was written: %s", msg.payload)
		default:
		}
	})
}

// TestReplayUnsubscribeSkipsOnlyForgottenSubscription verifies the per-item
// check does not drop other active subscriptions from the same replay.
func TestReplayUnsubscribeSkipsOnlyForgottenSubscription(t *testing.T) {
	client := newReplayTestClient(t)

	payloadA := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"]}`)
	payloadB := []byte(`{"method":"SUBSCRIBE","params":["ethusdt@trade"]}`)
	for _, payload := range [][]byte{payloadA, payloadB} {
		if err := client.Subscribe(payload); err != nil {
			t.Fatalf("Subscribe(%s) error = %v", payload, err)
		}
	}
	<-client.sendQueue
	<-client.sendQueue

	forgotten := false
	client.SetReplayTransform(func(p []byte) ([]byte, error) {
		if string(p) == string(payloadA) {
			forgotten = client.Unsubscribe(p)
		}
		return p, nil
	})

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if !forgotten {
		t.Fatal("Unsubscribe(payloadA) during the replay transform must return true")
	}
	if got := len(client.sendQueue); got != 1 {
		t.Fatalf("replay enqueued = %d, want 1 (only the remaining subscription)", got)
	}
	msg := <-client.sendQueue
	if string(msg.payload) != string(payloadB) {
		t.Fatalf("replayed payload = %q, want %q", msg.payload, payloadB)
	}
}

// TestReplayUnsubscribeDuringTransformFromAnotherGoroutineSkipsEnqueue runs
// the replay and the unsubscribe on separate goroutines, with the unsubscribe
// landing while the transform is paused after the snapshot was taken.
func TestReplayUnsubscribeDuringTransformFromAnotherGoroutineSkipsEnqueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := newReplayTestClient(t)

		payload := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"]}`)
		if !client.rememberSubscription(payload) {
			t.Fatal("rememberSubscription() must report a new subscription")
		}

		transformStarted := make(chan struct{})
		releaseTransform := make(chan struct{})
		var releaseOnce sync.Once
		release := func() {
			releaseOnce.Do(func() { close(releaseTransform) })
		}
		t.Cleanup(release)
		client.SetReplayTransform(func(p []byte) ([]byte, error) {
			close(transformStarted)
			<-releaseTransform
			return p, nil
		})

		done := make(chan error, 1)
		go func() {
			done <- client.replaySubscriptions()
		}()

		<-transformStarted
		if !client.Unsubscribe(payload) {
			t.Fatal("Unsubscribe() while replay is in its transform must return true")
		}
		release()

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("replaySubscriptions() error = %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("replaySubscriptions() did not finish")
		}
		if got := len(client.sendQueue); got != 0 {
			msg := <-client.sendQueue
			t.Fatalf("Unsubscribe returned true while replay was in flight, yet frame was enqueued: %s", msg.payload)
		}
	})
}

// TestWriterReplayErrorCallbackCanUnsubscribe verifies the writer reports a
// write error without holding internal state, so a callback that unsubscribes
// the failed payload returns promptly.
func TestWriterReplayErrorCallbackCanUnsubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		payload := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"]}`)
		writeErr := errors.New("write failed")
		unsubscribed := make(chan bool, 1)
		var client *BaseWsClient
		client = newReplayTestClient(t, WithErrorFunc(func(err error) {
			if errors.Is(err, writeErr) {
				unsubscribed <- client.Unsubscribe(payload)
			}
		}))
		client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, frame []byte) error {
			return writeErr
		}
		if !client.rememberSubscription(payload) {
			t.Fatal("rememberSubscription() must report a new subscription")
		}

		go client.runWriterLoop()
		client.sendQueue <- queuedMessage{opcode: replaySubscriptionsOpcode}
		synctest.Wait()

		select {
		case got := <-unsubscribed:
			if !got {
				t.Fatal("Unsubscribe() from the write error callback must return true")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("error callback did not finish Unsubscribe")
		}
	})
}

// TestUnsubscribeDoesNotWaitForBlockedReplayWrite verifies Unsubscribe never
// waits for an in-flight replay write: even while the writer is blocked
// sending a large subscription frame, Unsubscribe removes the subscription and
// returns immediately. The frame already being sent may still go out.
func TestUnsubscribeDoesNotWaitForBlockedReplayWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		payload := make([]byte, 12<<20)
		copy(payload, `{"method":"SUBSCRIBE","params":["btcusdt@trade"],"cursor":"`)

		writeStarted := make(chan struct{})
		writeFinished := make(chan struct{})
		releaseWrite := make(chan struct{})
		var releaseOnce sync.Once
		release := func() {
			releaseOnce.Do(func() { close(releaseWrite) })
		}
		t.Cleanup(release)

		client := newReplayTestClient(t)
		client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, frame []byte) error {
			if len(frame) != len(payload) {
				t.Errorf("replay frame length = %d, want %d", len(frame), len(payload))
			}
			close(writeStarted)
			<-releaseWrite
			close(writeFinished)
			return nil
		}
		if !client.rememberSubscription(payload) {
			t.Fatal("rememberSubscription() must report a new subscription")
		}

		go client.runWriterLoop()
		client.sendQueue <- queuedMessage{opcode: replaySubscriptionsOpcode}
		select {
		case <-writeStarted:
		case <-time.After(time.Second):
			t.Fatal("writer replay write did not start")
		}

		unsubscribed := make(chan bool, 1)
		go func() {
			unsubscribed <- client.Unsubscribe(payload)
		}()

		select {
		case got := <-unsubscribed:
			if !got {
				t.Fatal("Unsubscribe() must return true while the replay write is blocked")
			}
		case <-time.After(time.Second):
			t.Fatal("Unsubscribe() blocked on an in-flight replay write")
		}

		release()
		select {
		case <-writeFinished:
		case <-time.After(time.Second):
			t.Fatal("writer did not finish the blocked replay write after release")
		}
	})
}
