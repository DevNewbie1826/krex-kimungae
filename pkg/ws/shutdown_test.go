package ws

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

func TestDisconnectDisablesReconnectAndClosesEventQueue(t *testing.T) {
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
	client.reconnectEnabled.Store(true)

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}

	if client.reconnectEnabled.Load() {
		t.Fatal("reconnect must be disabled after Disconnect")
	}
	if !client.replayPending.CompareAndSwap(false, false) {
		t.Fatal("replayPending must remain false after manual Disconnect")
	}
	if client.ctx.Err() == nil {
		t.Fatal("context must be canceled after Disconnect")
	}

	select {
	case _, ok := <-client.eventQueue:
		if ok {
			t.Fatal("event queue must be closed after Disconnect")
		}
	default:
		t.Fatal("Disconnect must close the event queue before returning")
	}

	if err := client.Disconnect(); err != nil {
		t.Fatalf("second Disconnect() error = %v", err)
	}

	select {
	case <-client.reconnectSignal:
		t.Fatal("manual Disconnect must not signal reconnect")
	default:
	}
}

func TestDisconnectDrainsQueuedSendPayloads(t *testing.T) {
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

	for i := 0; i < 3; i++ {
		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("payload")}
	}

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}

	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("send queue retained %d messages after Disconnect, want 0", got)
	}
}

// A closed-channel receive stays ready forever; the drain must check comma-ok.
func TestDrainSendQueueReturnsAfterChannelClosed(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	// Queue a payload so the drain has real work before hitting the closed
	// channel, mirroring teardown with messages still in flight.
	client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("payload")}

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}

	done := make(chan struct{})
	go func() {
		client.drainSendQueue()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("drainSendQueue must return after sendQueue is closed, not spin")
	}
}

func TestEnqueueEventAfterDisconnectReturnsStopped(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}

	event := GetEvent()
	ok, err := client.enqueueEvent(event)
	if ok {
		t.Fatal("enqueueEvent after Disconnect must not enqueue")
	}
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("enqueueEvent error = %v, want %v", err, ErrStopped)
	}
	event.Release()
}

// Concurrent shutdown must close the queue synchronously without joining callbacks.
func TestConcurrentDisconnectReturnsStopped(t *testing.T) {
	const goroutines = 16
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			if err := client.Disconnect(); err != nil {
				t.Errorf("Disconnect() error = %v", err)
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent Disconnect calls deadlocked")
	}

	event := GetEvent()
	ok, err := client.enqueueEvent(event)
	if ok {
		t.Fatal("enqueueEvent after Disconnect must not enqueue")
	}
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("enqueueEvent error = %v, want %v", err, ErrStopped)
	}
	event.Release()
}
