package ws

import (
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

func TestConnectAppliesCompressionOption(t *testing.T) {
	tests := []struct {
		name        string
		compression bool
	}{
		{name: "default disabled", compression: false},
		{name: "enabled via option", compression: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := NewBaseWsClient("ws://example.invalid", WithCompression(tc.compression))
			t.Cleanup(func() {
				if err := client.Disconnect(); err != nil {
					t.Errorf("cleanup Disconnect() error = %v", err)
				}
			})
			client.reconnectEnabled.Store(false)
			wantErr := errors.New("dial failed")

			client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
				if option == nil {
					t.Fatal("client option must not be nil")
				}
				if option.PermessageDeflate.Enabled != tc.compression {
					t.Fatalf("compression=%v, want %v", option.PermessageDeflate.Enabled, tc.compression)
				}
				return nil, nil, wantErr
			}

			err := client.Connect()
			if !errors.Is(err, wantErr) {
				t.Fatalf("Connect() error = %v, want %v", err, wantErr)
			}
		})
	}
}

func TestConnectFailureReportsErrorCallback(t *testing.T) {
	errCh := make(chan error, 1)
	client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
		errCh <- err
	}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	client.reconnectEnabled.Store(false)
	wantErr := errors.New("dial failed")

	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		return nil, nil, wantErr
	}

	err := client.Connect()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Connect() error = %v, want %v", err, wantErr)
	}

	select {
	case gotErr := <-errCh:
		if !errors.Is(gotErr, wantErr) {
			t.Fatalf("error callback = %v, want %v", gotErr, wantErr)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("error callback must be invoked on connect failure")
	}
}

func TestConnectRegressionMutatorBehaviorUnchanged(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid", WithClientOptionMutator(func(option *gws.ClientOption) {
		option.HandshakeTimeout = 11 * time.Second
		option.NewDialer = func() (gws.Dialer, error) {
			return &net.Dialer{Timeout: 9 * time.Second}, nil
		}
	}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	client.reconnectEnabled.Store(false)
	wantErr := errors.New("dial failed")

	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		if option.HandshakeTimeout != 11*time.Second {
			t.Fatalf("HandshakeTimeout = %v, want %v", option.HandshakeTimeout, 11*time.Second)
		}

		dialer, err := option.NewDialer()
		if err != nil {
			t.Fatalf("NewDialer() error = %v", err)
		}
		nd, ok := dialer.(*net.Dialer)
		if !ok {
			t.Fatalf("dialer type = %T, want *net.Dialer", dialer)
		}
		if nd.Timeout != 9*time.Second {
			t.Fatalf("dial timeout = %v, want %v", nd.Timeout, 9*time.Second)
		}

		return nil, nil, wantErr
	}

	err := client.Connect()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Connect() error = %v, want %v", err, wantErr)
	}
}
