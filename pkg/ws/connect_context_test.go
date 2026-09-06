package ws

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func TestConnectContextDeadlineExceeded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewBaseWsClient("ws://example.invalid")
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.reconnectEnabled.Store(false)
		var called atomic.Int32

		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			called.Add(1)
			return nil, nil, errors.New("must not be called")
		}

		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		err := client.ConnectContext(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, context.DeadlineExceeded)
		}
		if called.Load() != 0 {
			t.Fatalf("newClientFunc called = %d, want 0", called.Load())
		}
	})
}

func TestConnectContextClampsHandshakeAndDialTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewBaseWsClient("ws://example.invalid")
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.reconnectEnabled.Store(false)
		wantErr := errors.New("dial failed")

		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(900*time.Millisecond))
		defer cancel()

		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			if option.HandshakeTimeout <= 0 {
				t.Fatalf("HandshakeTimeout must be > 0, got %v", option.HandshakeTimeout)
			}
			if option.HandshakeTimeout > 900*time.Millisecond {
				t.Fatalf("HandshakeTimeout = %v, must be <= %v", option.HandshakeTimeout, 900*time.Millisecond)
			}

			dialer, err := option.NewDialer()
			if err != nil {
				t.Fatalf("NewDialer() error = %v", err)
			}
			nd, ok := dialer.(*net.Dialer)
			if !ok {
				t.Fatalf("dialer type = %T, want *net.Dialer", dialer)
			}
			if nd.Timeout <= 0 || nd.Timeout > 900*time.Millisecond {
				t.Fatalf("dial timeout = %v, must be in (0, %v]", nd.Timeout, 900*time.Millisecond)
			}

			return nil, nil, wantErr
		}

		err := client.ConnectContext(ctx)
		if !errors.Is(err, wantErr) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, wantErr)
		}
	})
}

func TestConnectContextMutatorCompatibilityAndDeadlinePriority(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const keepAlive = 13 * time.Second
		client := NewBaseWsClient("ws://example.invalid", WithClientOptionMutator(func(option *gws.ClientOption) {
			if option.RequestHeader == nil {
				option.RequestHeader = make(http.Header)
			}
			option.RequestHeader.Set("X-Mutator", "applied")
			option.HandshakeTimeout = 15 * time.Second
			option.NewDialer = func() (gws.Dialer, error) {
				return &net.Dialer{Timeout: 12 * time.Second, KeepAlive: keepAlive}, nil
			}
		}))
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.reconnectEnabled.Store(false)
		wantErr := errors.New("dial failed")

		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Second))
		defer cancel()

		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			if got := option.RequestHeader.Get("X-Mutator"); got != "applied" {
				t.Fatalf("mutator header = %q, want %q", got, "applied")
			}
			if option.HandshakeTimeout <= 0 || option.HandshakeTimeout > time.Second {
				t.Fatalf("HandshakeTimeout = %v, must be in (0, %v]", option.HandshakeTimeout, time.Second)
			}

			dialer, err := option.NewDialer()
			if err != nil {
				t.Fatalf("NewDialer() error = %v", err)
			}
			nd, ok := dialer.(*net.Dialer)
			if !ok {
				t.Fatalf("dialer type = %T, want *net.Dialer", dialer)
			}
			if nd.KeepAlive != keepAlive {
				t.Fatalf("KeepAlive = %v, want %v", nd.KeepAlive, keepAlive)
			}
			if nd.Timeout <= 0 || nd.Timeout > time.Second {
				t.Fatalf("dial timeout = %v, must be in (0, %v]", nd.Timeout, time.Second)
			}

			return nil, nil, wantErr
		}

		err := client.ConnectContext(ctx)
		if !errors.Is(err, wantErr) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, wantErr)
		}
	})
}

func TestConnectAfterDisconnectDoesNotInstallConn(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	client.reconnectEnabled.Store(false)

	dialStarted := make(chan struct{})
	releaseDial := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseDial:
		default:
			close(releaseDial)
		}
	})
	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		close(dialStarted)
		<-releaseDial
		return new(gws.Conn), nil, nil
	}

	connectErr := make(chan error, 1)
	go func() {
		connectErr <- client.Connect()
	}()

	select {
	case <-dialStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("Connect did not invoke the dialer")
	}
	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	close(releaseDial)

	select {
	case err := <-connectErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Connect() error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("Connect() must return after Disconnect wins the race")
	}

	if client.isConnected.Load() {
		t.Fatal("connection must not be installed after Disconnect")
	}
	if client.currentConn() != nil {
		t.Fatal("client must not retain a connection after Disconnect")
	}
}
