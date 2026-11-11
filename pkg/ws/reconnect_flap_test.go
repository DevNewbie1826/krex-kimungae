package ws

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

func TestMonitorDampsAcceptThenDrop(t *testing.T) {
	accepted := make(chan struct{}, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		select {
		case accepted <- struct{}{}:
		default:
		}
		if err := socket.NetConn().Close(); err != nil {
			t.Errorf("close server connection: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}

	window := time.NewTimer(3 * time.Second)
	defer window.Stop()
	count := 0
	for {
		select {
		case <-accepted:
			count++
			if count > 2 {
				t.Fatalf("accepted %d connections within 3s, want at most 2 with default backoff", count)
			}
		case <-window.C:
			t.Logf("accepted %d connections in 3s with default backoff", count)
			return
		}
	}
}

func TestMonitorIncreasesBackoffAcrossShortConnections(t *testing.T) {
	const base = 100 * time.Millisecond
	var requests atomic.Int64
	accepted := make(chan time.Time, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// An initial HTTP failure makes the monitor own every successful dial.
		if requests.Add(1) == 1 {
			http.Error(w, "retry", http.StatusServiceUnavailable)
			return
		}
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		select {
		case accepted <- time.Now():
		default:
		}
		if err := socket.NetConn().Close(); err != nil {
			t.Errorf("close server connection: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = time.Second
			c.backoffJitter = 0
		})
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail Connect")
	}

	var previous time.Time
	for i := range 3 {
		select {
		case now := <-accepted:
			if i > 0 {
				want := base
				if i == 2 {
					want *= 3
				}
				if gap := now.Sub(previous); gap < want {
					t.Fatalf("short connection %d redial gap = %v, want at least %v", i, gap, want)
				}
			}
			previous = now
		case <-time.After(5 * time.Second):
			t.Fatalf("missing successful connection %d", i+1)
		}
	}
}

func TestMonitorReconnectsImmediatelyAfterLongLivedConnection(t *testing.T) {
	const base = 500 * time.Millisecond
	accepted := make(chan *gws.Conn, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close server connection: %v", err)
			}
		}()
		accepted <- socket
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = 3 * time.Second
			c.backoffJitter = 0
		})
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}

	// A short connection first leaves a retry history for the healthy one to reset.
	var healthy *gws.Conn
	for i := range 2 {
		select {
		case socket := <-accepted:
			if i == 0 {
				if err := socket.NetConn().Close(); err != nil {
					t.Fatalf("drop short connection: %v", err)
				}
			} else {
				healthy = socket
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("missing connection %d", i+1)
		}
	}
	lifetime := time.NewTimer(2 * base)
	defer lifetime.Stop()
	<-lifetime.C

	start := time.Now()
	if err := healthy.NetConn().Close(); err != nil {
		t.Fatalf("drop long lived connection: %v", err)
	}
	select {
	case <-accepted:
		t.Logf("healthy reconnect took %v", time.Since(start))
	case <-time.After(base / 2):
		t.Fatal("long lived connection acquired an added reconnect delay")
	}
}
