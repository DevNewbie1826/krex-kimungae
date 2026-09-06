package ws

import (
	"errors"
	"testing"
)

func TestDispatchEventQueueFullReportsErrorBeforeRelease(t *testing.T) {
	errCh := make(chan error, 1)
	order := make(chan string, 2)
	client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
		errCh <- err
		order <- "error"
	}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	for i := 0; i < cap(client.eventQueue); i++ {
		client.eventQueue <- &WrappedEvent{}
	}

	event := GetEvent()
	event.onRelease = func() {
		order <- "release"
	}

	client.dispatchEvent(event)

	select {
	case err := <-errCh:
		if !errors.Is(err, ErrEventQueueFull) {
			t.Fatalf("error = %v, want %v", err, ErrEventQueueFull)
		}
	default:
		t.Fatal("error callback must be invoked when event enqueue fails")
	}

	first := <-order
	second := <-order
	if first != "error" || second != "release" {
		t.Fatalf("callback order = [%s, %s], want [error, release]", first, second)
	}
}
