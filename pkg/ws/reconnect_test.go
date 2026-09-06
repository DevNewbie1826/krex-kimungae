package ws

import (
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func TestTransitionDisconnectedSetsReplayAndSignalWhenRecoverable(t *testing.T) {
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

	client.transitionDisconnected(nil)

	if client.isConnected.Load() {
		t.Fatal("client must be marked disconnected")
	}
	if !client.replayPending.Load() {
		t.Fatal("replayPending must be true after recoverable disconnect")
	}

	select {
	case <-client.reconnectSignal:
		// ok
	default:
		t.Fatal("reconnect signal must be emitted")
	}
}

func TestReconnectDelayUsesFiveToFifteenSecondBounds(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	if client.backoffBase != 5*time.Second {
		t.Fatalf("backoffBase = %v, want %v", client.backoffBase, 5*time.Second)
	}
	if client.backoffMax != 15*time.Second {
		t.Fatalf("backoffMax = %v, want %v", client.backoffMax, 15*time.Second)
	}

	client.randFloat64 = func() float64 { return 0 }
	if got := client.reconnectDelay(0); got != 5*time.Second {
		t.Fatalf("attempt0 delay = %v, want %v", got, 5*time.Second)
	}

	client.randFloat64 = func() float64 { return 1 }
	if got := client.reconnectDelay(10); got != 15*time.Second {
		t.Fatalf("max delay = %v, want %v", got, 15*time.Second)
	}
}

func TestInitialConnectFailureStartsMonitorRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errorsSeen := make(chan error, 2)
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
			errorsSeen <- err
		}))
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		wantErr := errors.New("dial failed")
		client.newClientFunc = func(gws.Event, *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			return nil, nil, wantErr
		}
		if err := client.Connect(); !errors.Is(err, wantErr) {
			t.Fatalf("Connect() error = %v, want %v", err, wantErr)
		}
		for attempt := 1; attempt <= 2; attempt++ {
			select {
			case err := <-errorsSeen:
				if !errors.Is(err, wantErr) {
					t.Fatalf("attempt %d callback = %v, want %v", attempt, err, wantErr)
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("connect error callback missing for attempt %d", attempt)
			}
		}
	})
}
