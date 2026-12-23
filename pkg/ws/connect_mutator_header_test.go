package ws

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

func TestConnectMutatorSetsRequestHeaderWithoutHeaderFunc(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid", WithClientOptionMutator(func(option *gws.ClientOption) {
		option.RequestHeader.Set("X-Auth", "1")
		option.HandshakeTimeout = 11 * time.Second
	}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	client.reconnectEnabled.Store(false)
	wantErr := errors.New("dial failed")

	if got := client.requestHeader(); got != nil {
		t.Fatalf("requestHeader() = %v, want nil without WithHeaderFunc", got)
	}

	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		if option == nil {
			t.Fatal("client option must not be nil")
		}
		if got := option.RequestHeader.Get("X-Auth"); got != "1" {
			t.Fatalf("RequestHeader X-Auth = %q, want %q", got, "1")
		}
		if option.HandshakeTimeout != 11*time.Second {
			t.Fatalf("HandshakeTimeout = %v, want %v", option.HandshakeTimeout, 11*time.Second)
		}
		return nil, nil, wantErr
	}

	err := client.Connect()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Connect() error = %v, want %v", err, wantErr)
	}
}

func TestConnectMutatorRunsAfterHeaderFunc(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid",
		WithHeaderFunc(func() http.Header {
			return http.Header{
				"X-From-Func": []string{"kept"},
				"X-Base":      []string{"from-header-func"},
			}
		}),
		WithClientOptionMutator(func(option *gws.ClientOption) {
			option.RequestHeader.Set("X-Auth", "1")
			option.RequestHeader.Set("X-Base", "from-mutator")
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	client.reconnectEnabled.Store(false)
	wantErr := errors.New("dial failed")

	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		if got := option.RequestHeader.Get("X-From-Func"); got != "kept" {
			t.Fatalf("RequestHeader X-From-Func = %q, want %q", got, "kept")
		}
		if got := option.RequestHeader.Get("X-Base"); got != "from-mutator" {
			t.Fatalf("RequestHeader X-Base = %q, want %q", got, "from-mutator")
		}
		if got := option.RequestHeader.Get("X-Auth"); got != "1" {
			t.Fatalf("RequestHeader X-Auth = %q, want %q", got, "1")
		}
		return nil, nil, wantErr
	}

	err := client.Connect()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Connect() error = %v, want %v", err, wantErr)
	}
}
