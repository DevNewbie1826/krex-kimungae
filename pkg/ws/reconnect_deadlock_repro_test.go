package ws

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

// Issue #43 defect 1: error callback runs with connectMu held, so re-entering
// Connect from the callback deadlocks.
func TestIssue43ConnectErrorCallbackReentersConnectWithoutDeadlock(t *testing.T) {
	wantErr := errors.New("issue43 dial failed")
	var attempts atomic.Int32
	reentered := make(chan error, 1)
	var client *BaseWsClient
	client = NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(error) {
		if attempts.Add(1) == 1 {
			reentered <- client.Connect()
		}
	}))
	client.reconnectEnabled.Store(false)
	client.newClientFunc = func(gws.Event, *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		return nil, nil, wantErr
	}
	t.Cleanup(func() { cleanupIssue43Client(t, client) })

	done := make(chan error, 1)
	go func() { done <- client.Connect() }()

	select {
	case err := <-done:
		if !errors.Is(err, wantErr) {
			t.Fatalf("Connect() error = %v, want %v", err, wantErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Connect deadlocked blocked on connectMu")
	}

	select {
	case err := <-reentered:
		if !errors.Is(err, wantErr) {
			t.Fatalf("reentrant Connect() error = %v, want %v", err, wantErr)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("error callback did not re-enter Connect synchronously")
	}
}

// Issue #43 defect 1: replay transform errors are reported while replayMu is
// held, so Disconnect from the error callback deadlocks.
func TestIssue43ReplayTransformErrorCallbackDisconnectsWithoutDeadlock(t *testing.T) {
	transformErr := errors.New("issue43 replay transform failed")
	errorSeen := make(chan error, 4)
	disconnectDone := make(chan error, 1)
	var disconnectOnce sync.Once
	var client *BaseWsClient
	client = NewBaseWsClient("ws://example.invalid",
		WithReplayTransform(func([]byte) ([]byte, error) {
			return nil, transformErr
		}),
		WithErrorFunc(func(err error) {
			select {
			case errorSeen <- err:
			default:
			}
			disconnectOnce.Do(func() {
				disconnectDone <- client.Disconnect()
			})
		}),
	)
	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.reconnectEnabled.Store(true)
	client.rememberSubscription([]byte(`{"type":"ticker","codes":["KRW-BTC"]}`))
	client.replayPending.Store(true)
	t.Cleanup(func() { cleanupIssue43Client(t, client) })

	go client.monitorConnection()

	select {
	case err := <-disconnectDone:
		if err != nil {
			t.Fatalf("Disconnect() from error callback error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: Disconnect blocked on replayMu")
	}

	select {
	case err := <-errorSeen:
		if err == nil {
			t.Fatal("error callback must receive the replay transform error")
		}
	default:
		t.Fatal("replay transform error did not reach the error callback")
	}
}

type issue43HeartbeatPeer struct {
	gws.BuiltinEventHandler
	connections atomic.Int32
	pings       atomic.Int32
}

func (p *issue43HeartbeatPeer) OnOpen(*gws.Conn) {
	p.connections.Add(1)
}

func (p *issue43HeartbeatPeer) OnPing(conn *gws.Conn, payload []byte) {
	p.pings.Add(1)
	p.BuiltinEventHandler.OnPing(conn, payload)
}

// Issue #43 defect 2: ping loop checks timeout before sending any ping, so
// WithPingTimeout <= WithPingInterval tears down a healthy connection without
// ever sending a ping.
func TestIssue43HeartbeatSendsPingBeforeTimeoutWhenTimeoutNotGreaterThanInterval(t *testing.T) {
	peer := &issue43HeartbeatPeer{}
	upgrader := gws.NewUpgrader(peer, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		defer func() { _ = socket.NetConn().Close() }()
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(2), WithPingTimeout(1),
		WithErrorFunc(func(error) {}))
	t.Cleanup(func() { cleanupIssue43Client(t, client) })

	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}

	time.Sleep(2600 * time.Millisecond)

	if got := peer.pings.Load(); got == 0 {
		t.Fatalf("torn down before any ping sent: pings=%d connections=%d connected=%v",
			got, peer.connections.Load(), client.isConnected.Load())
	}
	if got := peer.connections.Load(); got != 1 {
		t.Fatalf("healthy connection was reconnected: connections=%d, want 1", got)
	}
	if !client.isConnected.Load() {
		t.Fatal("healthy connection was torn down with WithPingTimeout <= WithPingInterval")
	}
}

type issue43ReplayServer struct {
	gws.BuiltinEventHandler
	conns    chan *gws.Conn
	messages chan issue43ReplayMessage
}

type issue43ReplayMessage struct {
	conn    *gws.Conn
	payload string
}

func (s *issue43ReplayServer) OnOpen(conn *gws.Conn) {
	s.conns <- conn
}

func (s *issue43ReplayServer) OnMessage(conn *gws.Conn, msg *gws.Message) {
	payload := string(msg.Bytes())
	_ = msg.Close()
	s.messages <- issue43ReplayMessage{conn: conn, payload: payload}
}

// Issue #43 defect 3: when every stored subscription is rejected by the replay
// transform, the replay was reported as complete and replayPending was cleared,
// silently losing the subscription. It must stay pending, report a summary
// error, and deliver once the transform accepts.
func TestIssue43AllRejectedReplayKeepsPendingAndDeliversLater(t *testing.T) {
	const payload = `{"type":"ticker","codes":["KRW-BTC"]}`
	transformErr := errors.New("issue43 cannot re-sign")
	const summaryMarker = "rejected all"

	serverHandler := &issue43ReplayServer{
		conns:    make(chan *gws.Conn, 8),
		messages: make(chan issue43ReplayMessage, 16),
	}
	upgrader := gws.NewUpgrader(serverHandler, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)

	var reject atomic.Bool
	reject.Store(true)
	errorsSeen := make(chan error, 64)
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithReplayTransform(func(stored []byte) ([]byte, error) {
			if reject.Load() {
				return nil, transformErr
			}
			return append([]byte(nil), stored...), nil
		}),
		WithErrorFunc(func(err error) {
			select {
			case errorsSeen <- err:
			default:
			}
		}),
	)
	client.backoffBase = 50 * time.Millisecond
	client.backoffMax = 100 * time.Millisecond
	client.backoffJitter = 0
	t.Cleanup(func() { cleanupIssue43Client(t, client) })

	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	first := receiveIssue43(t, serverHandler.conns, "initial connection")
	if err := client.Subscribe([]byte(payload)); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	initial := receiveIssue43(t, serverHandler.messages, "initial subscription")
	if initial.payload != payload {
		t.Fatalf("initial subscription = %q, want %q", initial.payload, payload)
	}

	// Drop the peer connection so the client reconnects and replays.
	if err := first.NetConn().Close(); err != nil {
		t.Fatalf("close first connection: %v", err)
	}
	second := receiveIssue43(t, serverHandler.conns, "reconnected connection")

	// Wait for the first replay attempt to report its transform rejection.
	deadline := time.After(3 * time.Second)
	transformReported := false
	for !transformReported {
		select {
		case err := <-errorsSeen:
			if errors.Is(err, transformErr) {
				transformReported = true
			}
		case <-deadline:
			t.Fatal("replay transform rejection was not reported")
		}
	}

	if !client.replayPending.Load() {
		t.Fatal("replayPending cleared after all rejected; subscription lost")
	}

	// A summary error must be reported after all payloads were rejected.
	summaryReported := false
	for !summaryReported {
		select {
		case err := <-errorsSeen:
			if err != nil && !errors.Is(err, transformErr) && strings.Contains(err.Error(), summaryMarker) {
				summaryReported = true
			}
		case <-deadline:
			t.Fatal("all-rejected replay did not report a summary error")
		}
	}

	// Still rejecting: the replacement connection must not receive frames.
	select {
	case msg := <-serverHandler.messages:
		t.Fatalf("rejected replay wrote payload %q on replacement connection", msg.payload)
	case <-time.After(100 * time.Millisecond):
	}

	// Accept on a later replay: the subscription must be delivered exactly once.
	reject.Store(false)
	delivered := false
	for !delivered {
		select {
		case msg := <-serverHandler.messages:
			if msg.conn == second && msg.payload == payload {
				delivered = true
			}
		case <-deadline:
			t.Fatal("subscription was not delivered after replay transform accepted")
		}
	}

	clearDeadline := time.Now().Add(time.Second)
	for client.replayPending.Load() {
		if time.Now().After(clearDeadline) {
			t.Fatal("replayPending did not clear after successful replay")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Issue #43 defect 3 (monitor replay path): when every subscription is
// rejected while the monitor replays on a live connection, replayPending must
// remain set and a later replay must deliver the stored subscription.
func TestIssue43MonitorAllRejectedReplayKeepsPendingAndRetries(t *testing.T) {
	const payload = `{"type":"ticker","codes":["KRW-BTC"]}`
	transformErr := errors.New("issue43 monitor transform failed")
	var allow atomic.Bool
	errorsSeen := make(chan error, 32)
	client := NewBaseWsClient("ws://example.invalid",
		WithReplayTransform(func(stored []byte) ([]byte, error) {
			if !allow.Load() {
				return nil, transformErr
			}
			return append([]byte(nil), stored...), nil
		}),
		WithErrorFunc(func(err error) {
			select {
			case errorsSeen <- err:
			default:
			}
		}),
	)
	client.backoffBase = 20 * time.Millisecond
	client.backoffMax = 20 * time.Millisecond
	client.backoffJitter = 0
	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.reconnectEnabled.Store(true)
	client.rememberSubscription([]byte(payload))
	client.replayPending.Store(true)
	t.Cleanup(func() { cleanupIssue43Client(t, client) })

	go client.monitorConnection()

	deadline := time.After(time.Second)
	summaryReported := false
	for !summaryReported {
		select {
		case err := <-errorsSeen:
			if err != nil && strings.Contains(err.Error(), "rejected all") {
				summaryReported = true
			}
		case <-deadline:
			t.Fatal("monitor all-rejected replay did not report a summary error; replayPending cleared after all rejected; subscription lost")
		}
	}
	if !client.replayPending.Load() {
		t.Fatal("replayPending cleared after all rejected; subscription lost")
	}

	allow.Store(true)
	select {
	case msg := <-client.sendQueue:
		if msg.opcode != gws.OpcodeText || string(msg.payload) != payload {
			t.Fatalf("retried replay message = %+v, want text %s", msg, payload)
		}
	case <-time.After(time.Second):
		t.Fatal("monitor did not retry all-rejected replay after transform accepted")
	}

	clearDeadline := time.Now().Add(time.Second)
	for client.replayPending.Load() {
		if time.Now().After(clearDeadline) {
			t.Fatal("replayPending did not clear after successful monitor replay")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func receiveIssue43[T any](t *testing.T, ch <-chan T, description string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatalf("deadline exceeded waiting for %s", description)
		var zero T
		return zero
	}
}

func cleanupIssue43Client(t *testing.T, client *BaseWsClient) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- client.Disconnect() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	case <-time.After(500 * time.Millisecond):
		// The unfixed code can deadlock cleanup; release the global clock so
		// later tests are not affected by the leaked client.
		client.cancel()
		client.stopClockOnce.Do(StopGlobalClock)
	}
}
