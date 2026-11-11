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

func TestReviewShortConnectionsKeepHistoryAfterReplayFailure(t *testing.T) {
	const base = 100 * time.Millisecond
	var requests atomic.Int64
	var replayErrors atomic.Int64
	accepted := make(chan time.Time, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			t.Errorf("drop: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithErrorFunc(func(err error) {
			if errors.Is(err, ErrSendQueueFull) || errors.Is(err, ErrClosed) {
				replayErrors.Add(1)
			}
		}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = time.Second
			c.backoffJitter = 0
			c.sendQueue = make(chan queuedMessage, 1)
			c.rememberSubscription([]byte("one"))
			c.rememberSubscription([]byte("two"))
			c.rememberSubscription([]byte("three"))
			c.replayPending.Store(true)
			c.writeMessageFunc = func(*gws.Conn, gws.Opcode, []byte) error {
				<-c.ctx.Done()
				return ErrStopped
			}
		})
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect: %v", err)
		}
	})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	var previous time.Time
	for i := range 3 {
		select {
		case now := <-accepted:
			if i > 0 {
				gap := now.Sub(previous)
				t.Logf("short connection %d gap=%v replayErrors=%d", i, gap, replayErrors.Load())
				if i == 2 && gap < 3*base {
					t.Fatalf("consecutive short connection lost retry history: gap=%v, want at least %v", gap, 3*base)
				}
			}
			previous = now
		case <-time.After(5 * time.Second):
			t.Fatalf("missing connection %d", i+1)
		}
	}
}

func TestReviewLongLivedExternalReconnectKeepsImmediateRecovery(t *testing.T) {
	const base = 100 * time.Millisecond
	var requests atomic.Int64
	accepted := make(chan *gws.Conn, 8)
	backoffStarted := make(chan struct{}, 1)
	manualObserved := make(chan struct{}, 1)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n == 1 {
			http.Error(w, "retry", http.StatusServiceUnavailable)
			return
		}
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close: %v", err)
			}
		}()
		accepted <- socket
		if n <= 4 {
			return
		}
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = 900 * time.Millisecond
			c.backoffJitter = 0.1
			// Observe lifecycle state through the existing jitter hook.
			c.randFloat64 = func() float64 {
				if requests.Load() == 4 && !c.isConnected.Load() {
					select {
					case backoffStarted <- struct{}{}:
					default:
					}
				}
				if requests.Load() == 5 && c.isConnected.Load() {
					select {
					case manualObserved <- struct{}{}:
					default:
					}
				}
				return 0.5
			}
		})
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect: %v", err)
		}
	})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	select {
	case <-backoffStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("third short connection never entered flap delay")
	}
	for range 3 {
		<-accepted
	}
	if err := client.Connect(); err != nil {
		t.Fatalf("manual Connect: %v", err)
	}
	healthy := <-accepted
	manualStart := time.Now()
	select {
	case <-manualObserved:
	case <-time.After(5 * time.Second):
		t.Fatal("monitor did not observe manual connection")
	}
	lifetime := time.Since(manualStart)
	if lifetime < base {
		t.Fatalf("fixture must be long lived: %v", lifetime)
	}
	t.Logf("manual connection already lived %v before monitor re-dated it", lifetime)
	if err := healthy.NetConn().Close(); err != nil {
		t.Fatalf("drop healthy connection: %v", err)
	}
	select {
	case <-accepted:
	case <-time.After(base / 2):
		t.Fatal("long-lived manual connection acquired an added flap delay")
	}
}

func TestReviewHealthyReplayRetainsBackoffWithQueuedDisconnectSignal(t *testing.T) {
	const base = 200 * time.Millisecond
	var requests atomic.Int64
	accepted := make(chan *gws.Conn, 2)
	backoffStarted := make(chan struct{}, 1)
	replayErrors := make(chan time.Time, 8)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= 3 {
			http.Error(w, "retry", http.StatusServiceUnavailable)
			return
		}
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close: %v", err)
			}
		}()
		accepted <- socket
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithErrorFunc(func(err error) {
			if errors.Is(err, ErrSendQueueFull) {
				select {
				case replayErrors <- time.Now():
				default:
				}
			}
		}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 4
			c.backoffMax = time.Second
			c.backoffJitter = 0.1
			c.randFloat64 = func() float64 {
				if requests.Load() == 3 && !c.isConnected.Load() {
					select {
					case backoffStarted <- struct{}{}:
					default:
					}
				}
				return 0.5
			}
			c.sendQueue = make(chan queuedMessage, 1)
			c.rememberSubscription([]byte("one"))
			c.rememberSubscription([]byte("two"))
			c.rememberSubscription([]byte("three"))
			c.writeMessageFunc = func(*gws.Conn, gws.Opcode, []byte) error {
				<-c.ctx.Done()
				return ErrStopped
			}
		})
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect: %v", err)
		}
	})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	select {
	case <-backoffStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("monitor did not enter the 800ms failed-dial wait")
	}

	if err := client.Connect(); err != nil {
		t.Fatalf("first external Connect: %v", err)
	}
	select {
	case socket := <-accepted:
		if err := socket.NetConn().Close(); err != nil {
			t.Fatalf("drop first external connection: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first external connection was not accepted")
	}
	// Observe the actual disconnect signal, then leave it queued as production does.
	select {
	case <-client.reconnectSignal:
		client.signalReconnect()
	case <-time.After(5 * time.Second):
		t.Fatal("first external disconnect was not signaled")
	}
	if err := client.Connect(); err != nil {
		t.Fatalf("healthy external Connect: %v", err)
	}
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("healthy external connection was not accepted")
	}
	healthyAt := time.Now()

	var first time.Time
	for i := range 2 {
		select {
		case now := <-replayErrors:
			if i == 0 {
				first = now
				if lifetime := first.Sub(healthyAt); lifetime < base {
					t.Fatalf("fixture was not long lived before replay: %v", lifetime)
				}
			} else {
				gap := now.Sub(first)
				t.Logf("healthy age at replay=%v, replay retry gap=%v, required gap=%v",
					first.Sub(healthyAt), gap, base)
				if gap < base {
					t.Fatalf("a queued old disconnect bypassed healthy replay backoff: %v < %v", gap, base)
				}
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("missing replay error %d", i+1)
		}
	}
}
