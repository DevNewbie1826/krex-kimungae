package ws

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

type flapCloseEvent struct {
	gws.Event
	readers *sync.WaitGroup
}

func (e *flapCloseEvent) OnClose(conn *gws.Conn, err error) {
	defer e.readers.Done()
	e.Event.OnClose(conn, err)
}

func waitFlapWorkers(t *testing.T, workers *sync.WaitGroup, name string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		workers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not shut down", name)
	}
}

func newFlapServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	var handlers sync.WaitGroup
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		handler(w, r)
	}))
	t.Cleanup(func() {
		server.Close()
		waitFlapWorkers(t, &handlers, "server handlers")
	})
	return server
}

func newFlapClient(t *testing.T, url string, options ...Option) (*BaseWsClient, func()) {
	t.Helper()
	client := NewBaseWsClient(url, options...)
	// Own the existing loops in the fixture so Disconnect can be followed by
	// joins. Start them after the initial caller's Connect, before observing it.
	for _, once := range []*sync.Once{&client.monitorOnce, &client.writerOnce, &client.pingOnce, &client.eventLoopOnce} {
		once.Do(func() {})
	}
	var workers, readers sync.WaitGroup
	client.newClientFunc = func(event gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		readers.Add(1)
		conn, response, err := gws.NewClient(&flapCloseEvent{Event: event, readers: &readers}, option)
		if err != nil {
			readers.Done()
		}
		return conn, response, err
	}
	t.Cleanup(func() {
		// Finish any installation before canceling, so every successful dial
		// has a ReadLoop and corresponding OnClose to join.
		client.connectMu.Lock()
		err := client.Disconnect()
		client.connectMu.Unlock()
		if err != nil {
			t.Errorf("Disconnect: %v", err)
		}
		waitFlapWorkers(t, &workers, "client loops")
		waitFlapWorkers(t, &readers, "client close callbacks")
	})
	return client, func() {
		for _, run := range []func(){client.runEventLoop, client.ping, client.runWriterLoop, client.monitorConnection} {
			workers.Go(run)
		}
	}
}

func TestMonitorDampsAcceptThenDrop(t *testing.T) {
	accepted := make(chan struct{}, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
	})

	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}))
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	startLoops()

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
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
	})

	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = time.Second
			c.backoffJitter = 0
		})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail Connect")
	}
	startLoops()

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
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
	})

	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(error) {}),
		func(c *BaseWsClient) {
			c.backoffBase = base
			c.backoffFactor = 3
			c.backoffMax = 3 * time.Second
			c.backoffJitter = 0
		})
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	startLoops()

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
	replayFailure := errors.New("subscription write failed")
	replayErrors := make(chan struct{}, 4)
	accepted := make(chan time.Time, 3)
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close server connection: %v", err)
			}
		}()
		socket.ReadLoop()
	})
	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithErrorFunc(func(err error) {
			if errors.Is(err, replayFailure) {
				select {
				case replayErrors <- struct{}{}:
				default:
				}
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
				return replayFailure
			}
		})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	startLoops()
	var previous time.Time
	for i := range 3 {
		select {
		case now := <-accepted:
			select {
			case <-replayErrors:
			case <-time.After(5 * time.Second):
				t.Fatal("writer did not report the replay failure")
			}
			if i > 0 {
				gap := now.Sub(previous)
				want := base
				if i == 2 {
					want *= 3
				}
				t.Logf("short connection %d gap=%v after writer replay failure", i, gap)
				if gap < want {
					t.Fatalf("consecutive short connection lost retry history: gap=%v, want at least %v", gap, want)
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
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
	})
	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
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
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	startLoops()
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
	healthyObserved := make(chan struct{}, 1)
	replayErrors := make(chan error, 8)
	received := make(chan string, 8)
	replayStarted := make(chan struct{}, 1)
	releaseReplay := make(chan struct{})
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := newFlapServer(t, func(w http.ResponseWriter, r *http.Request) {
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
		for {
			message, err := socket.ReadMessage()
			if err != nil {
				return
			}
			received <- string(message.Bytes())
			if err := message.Close(); err != nil {
				t.Errorf("close message: %v", err)
			}
		}
	})

	client, startLoops := newFlapClient(t, "ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithErrorFunc(func(err error) {
			if errors.Is(err, ErrSendQueueFull) {
				select {
				case replayErrors <- err:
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
				if requests.Load() == 5 && c.isConnected.Load() {
					select {
					case healthyObserved <- struct{}{}:
					default:
					}
				}
				return 0.5
			}
			c.sendQueue = make(chan queuedMessage, 1)
			c.rememberSubscription([]byte("one"))
			c.rememberSubscription([]byte("two"))
			c.rememberSubscription([]byte("three"))
			c.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
				if string(payload) == "one" {
					select {
					case replayStarted <- struct{}{}:
					default:
					}
					select {
					case <-releaseReplay:
					case <-c.ctx.Done():
						return ErrStopped
					}
				}
				return conn.WriteMessage(opcode, payload)
			}
		})
	if err := client.Connect(); err == nil {
		t.Fatal("initial HTTP 503 must fail")
	}
	startLoops()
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
	select {
	case <-healthyObserved:
	case <-time.After(5 * time.Second):
		t.Fatal("monitor did not observe the healthy external installation")
	}
	if client.replayPending.Load() {
		t.Fatal("installation must transfer replay to the writer")
	}
	select {
	case <-replayStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not start the replay sentinel")
	}
	// The sentinel consumes one queue slot regardless of subscription count.
	// A fresh send must follow all three subscriptions even with capacity one.
	if err := client.Send([]byte("marker")); err != nil {
		t.Fatalf("queue fresh send after replay handoff: %v", err)
	}
	close(releaseReplay)
	for _, want := range []string{"one", "two", "three", "marker"} {
		select {
		case got := <-received:
			if got != want {
				t.Fatalf("wire message = %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("missing wire message %q", want)
		}
	}
	select {
	case extra := <-received:
		t.Fatalf("stale disconnect signal duplicated replay: %q", extra)
	case err := <-replayErrors:
		t.Fatalf("writer replay encountered monitor queue pressure: %v", err)
	case <-time.After(2 * base):
	}
	if got := requests.Load(); got != 5 {
		t.Fatalf("healthy connection redialed after a stale signal: requests=%d, want 5", got)
	}
	t.Log("one-slot writer replay delivered one, two, three, marker exactly once despite stale disconnect signal")
}
