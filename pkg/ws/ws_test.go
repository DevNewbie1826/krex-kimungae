package ws

import (
	"context"
	"errors"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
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
	wantErr := errors.New("dial failed")

	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		return nil, nil, wantErr
	}
	t.Cleanup(func() { _ = client.Disconnect() })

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
	client.reconnectEnabled.Store(false)
	t.Cleanup(func() { _ = client.Disconnect() })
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

func TestConnectContextDeadlineExceeded(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	client.reconnectEnabled.Store(false)
	t.Cleanup(func() { _ = client.Disconnect() })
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
}

func TestConnectContextClampsHandshakeAndDialTimeout(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	client.reconnectEnabled.Store(false)
	t.Cleanup(func() { _ = client.Disconnect() })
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
}

func TestConnectContextMutatorCompatibilityAndDeadlinePriority(t *testing.T) {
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
	client.reconnectEnabled.Store(false)
	t.Cleanup(func() { _ = client.Disconnect() })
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
}

func TestDisconnectDisablesReconnectAndClosesEventQueue(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.reconnectEnabled.Store(true)

	if err := client.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	if err := client.Disconnect(); err != nil {
		t.Fatalf("second Disconnect() error = %v", err)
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

	// The event queue is closed by a detached closer once the read loop
	// drains, so closure happens shortly after Disconnect returns (no read
	// loops run in this test, so it is immediate in practice). Poll for it.
	waitUntil(t, 200*time.Millisecond, func() bool {
		select {
		case _, ok := <-client.eventQueue:
			return !ok
		default:
			return false
		}
	})

	select {
	case <-client.reconnectSignal:
		t.Fatal("manual Disconnect must not signal reconnect")
	default:
	}
}

func TestSendDoesNotRememberSubscriptions(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Send(payload); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 0 {
		t.Fatalf("subscription count = %d, want 0", len(subs))
	}

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodeText {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodeText)
	}
	if string(msg.payload) != string(payload) {
		t.Fatalf("payload mismatch\n got: %s\nwant: %s", msg.payload, payload)
	}

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("replay enqueued = %d, want 0", got)
	}
}

func TestSubscribeDeduplicatesSubscriptionAndReplayEnqueuesOnce(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("first Subscribe() error = %v", err)
	}
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("second Subscribe() error = %v", err)
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 1 {
		t.Fatalf("subscription count = %d, want 1", len(subs))
	}

	<-client.sendQueue
	<-client.sendQueue

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}

	if got := len(client.sendQueue); got != 1 {
		t.Fatalf("replay enqueued = %d, want 1", got)
	}

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodeText {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodeText)
	}
	if string(msg.payload) != string(payload) {
		t.Fatalf("payload mismatch\n got: %s\nwant: %s", msg.payload, payload)
	}
}

func TestUnsubscribeRemovesOnlyTargetAndPreventsReplay(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payloadA := []byte(`[ {"ticket":"a"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	payloadB := []byte(`[ {"ticket":"b"}, {"type":"ticker","codes":["KRW-ETH"]} ]`)

	if err := client.Subscribe(payloadA); err != nil {
		t.Fatalf("Subscribe(payloadA) error = %v", err)
	}
	if err := client.Subscribe(payloadB); err != nil {
		t.Fatalf("Subscribe(payloadB) error = %v", err)
	}

	<-client.sendQueue
	<-client.sendQueue

	if !client.Unsubscribe(payloadA) {
		t.Fatal("Unsubscribe(payloadA) must return true")
	}
	if client.Unsubscribe(payloadA) {
		t.Fatal("second Unsubscribe(payloadA) must return false")
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 1 {
		t.Fatalf("subscription count = %d, want 1", len(subs))
	}
	if string(subs[0]) != string(payloadB) {
		t.Fatalf("remaining subscription mismatch\n got: %s\nwant: %s", subs[0], payloadB)
	}

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}

	if got := len(client.sendQueue); got != 1 {
		t.Fatalf("replay enqueued = %d, want 1", got)
	}
	msg := <-client.sendQueue
	if string(msg.payload) != string(payloadB) {
		t.Fatalf("replay payload mismatch\n got: %s\nwant: %s", msg.payload, payloadB)
	}

	if !client.Unsubscribe(payloadB) {
		t.Fatal("Unsubscribe(payloadB) must return true")
	}
	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("replay after removing all = %d, want 0", got)
	}
}

func TestUnsubscribeReturnsFalseForEmptyOrUnknownPayload(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	if client.Unsubscribe(nil) {
		t.Fatal("Unsubscribe(nil) must return false")
	}
	if client.Unsubscribe([]byte{}) {
		t.Fatal("Unsubscribe(empty) must return false")
	}
	if client.Unsubscribe([]byte("not-found")) {
		t.Fatal("Unsubscribe(unknown) must return false")
	}
}

func TestTransitionDisconnectedSetsReplayAndSignalWhenRecoverable(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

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
	client := NewBaseWsClient("ws://example.invalid")
	client.backoffBase = 5 * time.Millisecond
	client.backoffFactor = 1
	client.backoffMax = 5 * time.Millisecond
	client.backoffJitter = 0

	wantErr := errors.New("dial failed")
	var attempts atomic.Int32
	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		attempts.Add(1)
		return nil, nil, wantErr
	}

	if err := client.Connect(); !errors.Is(err, wantErr) {
		t.Fatalf("Connect() error = %v, want %v", err, wantErr)
	}
	t.Cleanup(func() { _ = client.Disconnect() })

	waitUntil(t, 300*time.Millisecond, func() bool {
		return attempts.Load() >= 2
	})
}

func TestMonitorRetriesReplayUntilQueuePressureClears(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	client.backoffBase = 5 * time.Millisecond
	client.backoffFactor = 1
	client.backoffMax = 5 * time.Millisecond
	client.backoffJitter = 0

	conn := new(gws.Conn)
	client.stateMu.Lock()
	client.conn = conn
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	client.rememberSubscription(payload)

	for i := 0; i < cap(client.sendQueue); i++ {
		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("occupied")}
	}

	client.replayPending.Store(true)
	go client.monitorConnection()
	t.Cleanup(func() { _ = client.Disconnect() })

	time.Sleep(30 * time.Millisecond)
	if !client.replayPending.Load() {
		t.Fatal("replayPending must remain true while replay is failing")
	}

	<-client.sendQueue

	waitUntil(t, 300*time.Millisecond, func() bool {
		return !client.replayPending.Load()
	})

	found := false
	for len(client.sendQueue) > 0 {
		msg := <-client.sendQueue
		if msg.opcode == gws.OpcodeText && string(msg.payload) == string(payload) {
			found = true
		}
	}
	if !found {
		t.Fatal("replayed subscription payload was not enqueued")
	}
}

// TestMonitorPreservesReplayPendingWhenDisconnectedDuringReplay locks the
// replay-pending-overwrite fix: the monitor must not clear replayPending when
// the connection it replayed onto is no longer live.
//
// Interleaving under test: the monitor's top-of-loop connected-check passes
// on a live connection; the peer closes before the monitor captures replayGen;
// transitionDisconnected tears the connection down (conn=nil,
// isConnected=false), bumps connGen, and re-arms replayPending=true. The
// monitor then captures the post-disconnect generation and, once its replay
// enqueues complete, runs the post-replay clear. Because the disconnect
// happened BEFORE the capture, connGen is unchanged between capture and clear,
// so a generation-only guard cannot tell this apart from a clean replay on a
// live connection — it would clear the flag and the reconnected monitor would
// never replay the subscriptions. The clear must therefore ALSO require the
// connection to still be live.
//
// The test drives the exact production clear path (clearReplayPendingIfLive)
// synchronously: replaySubscriptions cannot return nil while the connection
// is down (enqueueSend fails with ErrClosed on a nil conn), so the monitor
// itself cannot reach the clear in a disconnected state — the clear predicate
// is the unit under test. Part 1 asserts the disconnected state preserves the
// flag; part 2 asserts a live connection with a matching generation still
// clears it, guarding against an always-true predicate. No goroutines are
// involved, so a regression fails the assertion instead of hanging the suite.
func TestMonitorPreservesReplayPendingWhenDisconnectedDuringReplay(t *testing.T) {
	// Part 1: disconnected during replay — replayPending must survive the clear.
	client := NewBaseWsClient("ws://example.invalid")

	// Live connection with a pending replay, as at the top of a monitor cycle.
	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.reconnectEnabled.Store(true)
	client.replayPending.Store(true)

	// The peer closes between the monitor's connected-check and its replayGen
	// capture: the connection is torn down, the generation bumps, and
	// replayPending is re-armed for the reconnect.
	client.transitionDisconnected(nil)
	if client.isConnected.Load() {
		t.Fatal("transitionDisconnected must mark the client disconnected")
	}
	if client.currentConn() != nil {
		t.Fatal("transitionDisconnected must clear the connection")
	}
	if !client.replayPending.Load() {
		t.Fatal("replayPending must be re-armed by the recoverable disconnect")
	}

	// The monitor now captures the post-disconnect generation and its replay
	// enqueues complete; the post-replay clear must NOT fire because the
	// connection is no longer live.
	replayGen := client.connGen.Load()
	client.clearReplayPendingIfLive(replayGen)

	if !client.replayPending.Load() {
		t.Fatal("replayPending must remain true after the post-replay clear when the connection is no longer live: the reconnected monitor would otherwise never replay the subscriptions")
	}

	// Part 2: live connection with a matching generation — the clear must still
	// fire so a healthy replay does not leave the flag set forever.
	live := NewBaseWsClient("ws://example.invalid")
	live.stateMu.Lock()
	live.conn = new(gws.Conn)
	live.stateMu.Unlock()
	live.isConnected.Store(true)
	live.reconnectEnabled.Store(true)
	live.replayPending.Store(true)

	live.clearReplayPendingIfLive(live.connGen.Load())

	if live.replayPending.Load() {
		t.Fatal("replayPending must clear when the replay ran on the still-live connection with an unchanged generation")
	}
}

func TestDispatchEventQueueFullReportsErrorBeforeRelease(t *testing.T) {
	errCh := make(chan error, 1)
	order := make(chan string, 2)
	client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
		errCh <- err
		order <- "error"
	}))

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

func TestWriterWriteFailureReportsErrorCallback(t *testing.T) {
	wantErr := errors.New("write failed")
	errCh := make(chan error, 1)
	client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
		errCh <- err
	}))

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
		return wantErr
	}

	go client.runWriterLoop()
	t.Cleanup(func() { _ = client.Disconnect() })

	client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("hello")}

	select {
	case gotErr := <-errCh:
		if !errors.Is(gotErr, wantErr) {
			t.Fatalf("error callback = %v, want %v", gotErr, wantErr)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("error callback must be invoked on write failure")
	}
}

func TestDisconnectedWriterDropsTextAndReportsError(t *testing.T) {
	errCh := make(chan error, 1)
	writeCh := make(chan queuedMessage, 1)
	client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
		errCh <- err
	}))
	client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
		msg := queuedMessage{opcode: opcode}
		if len(payload) > 0 {
			msg.payload = append([]byte(nil), payload...)
		}
		writeCh <- msg
		return nil
	}

	go client.runWriterLoop()
	t.Cleanup(func() { _ = client.Disconnect() })

	client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("queued-text")}

	select {
	case gotErr := <-errCh:
		if !errors.Is(gotErr, ErrClosed) {
			t.Fatalf("error callback = %v, want %v", gotErr, ErrClosed)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("error callback must be invoked when disconnected writer drops text")
	}

	select {
	case <-writeCh:
		t.Fatal("disconnected writer must not write dropped text message")
	case <-time.After(30 * time.Millisecond):
	}

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)
	client.signalReconnect()

	select {
	case <-writeCh:
		t.Fatal("dropped text message must not be retried by library")
	case <-time.After(80 * time.Millisecond):
	}
}

func TestOnPingEchoesPingPayload(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	w := &eventWrapper{c: client}
	const want = "ping-payload"
	payload := []byte(want)
	w.OnPing(nil, payload)

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodePong {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodePong)
	}
	if string(msg.payload) != want {
		t.Fatalf("pong payload = %q, want %q", msg.payload, want)
	}

	payload[0] = 'X'
	if string(msg.payload) != want {
		t.Fatal("pong payload must be a copy, not an alias of the ping payload")
	}
}

func TestConnectAfterDisconnectDoesNotInstallConn(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	client.reconnectEnabled.Store(false)

	dialStarted := make(chan struct{})
	releaseDial := make(chan struct{})
	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		close(dialStarted)
		<-releaseDial
		return new(gws.Conn), nil, nil
	}

	connectErr := make(chan error, 1)
	go func() {
		connectErr <- client.Connect()
	}()

	<-dialStarted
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

func TestSubscribeDoesNotRegisterWhenSendFails(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); !errors.Is(err, ErrClosed) {
		t.Fatalf("Subscribe() error = %v, want %v", err, ErrClosed)
	}
	if got := len(client.snapshotSubscriptions()); got != 0 {
		t.Fatalf("subscription count = %d, want 0 after failed Subscribe", got)
	}
}

func TestSubscribeRollsBackRegistrationWhenQueueIsFull(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	for i := 0; i < cap(client.sendQueue); i++ {
		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("occupied")}
	}

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); !errors.Is(err, ErrSendQueueFull) {
		t.Fatalf("Subscribe() error = %v, want %v", err, ErrSendQueueFull)
	}
	if got := len(client.snapshotSubscriptions()); got != 0 {
		t.Fatalf("subscription count = %d, want 0 after failed Subscribe", got)
	}
}

func TestDisconnectDrainsQueuedSendPayloads(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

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

// TestDrainSendQueueReturnsAfterChannelClosed locks the closed-channel guard
// in drainSendQueue. runWriterLoop calls drainSendQueue on cancellation, which
// races Disconnect's closeSendQueue, so the drain can observe an already
// closed sendQueue. A receive on a closed channel is always ready, so a drain
// that ignores the comma-ok result never reaches its default branch and
// busy-spins on the zero value forever, pinning a CPU core. The test drives
// the production teardown (Disconnect closes sendQueue), then runs
// drainSendQueue in a goroutine and asserts it returns promptly via a
// select+time.After guard: without the fix the drain never returns and the
// 2s timer trips, failing the test.
func TestDrainSendQueueReturnsAfterChannelClosed(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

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

// TestConcurrentDisconnectReturnsStopped hammers Disconnect from many
// goroutines at once. It must not deadlock (no synchronous read-loop join),
// and once every Disconnect has returned, enqueueEvent must report ErrStopped
// — the event queue is closed synchronously before Disconnect returns, so a
// post-Disconnect producer can never send on the closed channel.
func TestConcurrentDisconnectReturnsStopped(t *testing.T) {
	const goroutines = 16
	client := NewBaseWsClient("ws://example.invalid")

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

func TestGlobalClockRefCount(t *testing.T) {
	clockMu.Lock()
	clockRefs = 0
	clockMu.Unlock()

	StartGlobalClock()
	clockMu.Lock()
	if got := clockRefs; got != 1 {
		t.Fatalf("refs after first Start = %d, want 1", got)
	}
	clockMu.Unlock()
	StartGlobalClock()
	clockMu.Lock()
	if got := clockRefs; got != 2 {
		t.Fatalf("refs after second Start = %d, want 2", got)
	}
	clockMu.Unlock()

	StopGlobalClock()
	clockMu.Lock()
	stopped := globalCancel == nil
	clockMu.Unlock()
	if stopped {
		t.Fatal("clock must keep running while clients are active")
	}

	StopGlobalClock()
	clockMu.Lock()
	stopped = globalCancel == nil
	clockMu.Unlock()
	if !stopped {
		t.Fatal("clock must stop once the last client is gone")
	}

	if GetNow() <= 0 {
		t.Fatal("GetNow must return a positive reading")
	}

	StartGlobalClock() // restore a running clock for subsequent tests
}

func TestHeartbeatTimeoutUsesMonotonicElapsed(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")

	first := GetNow()
	time.Sleep(2 * time.Millisecond)
	if second := GetNow(); second < first {
		t.Fatalf("clock moved backward: %d -> %d", first, second)
	}

	client.updateHeartbeat()
	last := client.lastHeartbeat.Load()
	if last <= 0 {
		t.Fatal("lastHeartbeat must be set after updateHeartbeat")
	}

	if client.isHeartbeatTimedOut(last, 90*time.Second) {
		t.Fatal("no elapsed time must not time out")
	}
	if !client.isHeartbeatTimedOut(last+int64(91*time.Second), 90*time.Second) {
		t.Fatal("elapsed time beyond the timeout must time out")
	}
	if client.isHeartbeatTimedOut(last-int64(time.Hour), 90*time.Second) {
		t.Fatal("negative elapsed time must not time out")
	}
}

// serverProtocolViolator is a gws server handler that, on connect, sends a
// frame with the RSV1 bit set. No compression extension is negotiated, so a
// conforming client must fail the connection with a protocol error. krex
// surfaces that read-loop error through OnClose → reportError, i.e. on the
// read-loop goroutine itself.
type serverProtocolViolator struct {
	gws.BuiltinEventHandler
}

func (serverProtocolViolator) OnOpen(socket *gws.Conn) {
	// FIN=1, RSV1=1, opcode=1 (text), zero-length payload.
	_, _ = socket.NetConn().Write([]byte{0xC1, 0x00})
}

// silentLogger quiets gws' default log output for the test server.
type silentLogger struct{}

func (silentLogger) Error(v ...any) {}

// TestDisconnectFromReadLoopCallbackDoesNotSelfDeadlock exercises the exact
// scenario the non-joining Disconnect was written for: a gws callback running
// on the read-loop goroutine calls client.Disconnect(). gws runs OnOpen/
// OnMessage/OnClose synchronously inside Conn.ReadLoop, so the error func
// invoked from OnClose here executes on the read-loop goroutine. Disconnect
// must return without joining that goroutine — joining would wait for the very
// callback still on its stack, self-deadlocking forever. A text-message +
// WithHandlerFunc variant would NOT exercise this path: krex dispatches
// handler events to the worker pool, not the read loop, so the protocol
// violation is used instead to force the read-loop error callback.
func TestDisconnectFromReadLoopCallbackDoesNotSelfDeadlock(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := listener.Addr().String()
	// Intentionally not closed: gws' RunListener busy-spins on a closed
	// listener, while leaving it open parks the accept loop until process
	// exit. The client connection itself is closed by Disconnect below.
	_ = listener

	server := gws.NewServer(&serverProtocolViolator{}, &gws.ServerOption{
		Logger: silentLogger{},
	})
	go func() { _ = server.RunListener(listener) }()

	disconnectDone := make(chan error, 1)
	callbackFired := make(chan struct{})
	var callbackOnce sync.Once

	var client *BaseWsClient
	client = NewBaseWsClient("ws://"+addr, WithErrorFunc(func(err error) {
		callbackOnce.Do(func() {
			close(callbackFired)
			disconnectDone <- client.Disconnect()
		})
	}))
	t.Cleanup(func() { _ = client.Disconnect() })

	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}

	select {
	case <-callbackFired:
	case <-time.After(3 * time.Second):
		t.Fatal("read-loop error callback never fired")
	}

	// Disconnect is called while its caller is still on the read-loop stack.
	// If it tried to join the read loop, this select would time out instead
	// of hanging the suite.
	select {
	case err := <-disconnectDone:
		if err != nil {
			t.Fatalf("Disconnect() from read-loop callback error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Disconnect() from a read-loop callback self-deadlocked")
	}
}

// ctxBlockingDialer implements DialContext and blocks until the context is
// cancelled, simulating a dial that would otherwise never return on its own.
type ctxBlockingDialer struct{}

func (ctxBlockingDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("ctxBlockingDialer.Dial must not be called")
}

func (ctxBlockingDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// dialOnlyDialer implements only gws.Dialer's Dial method, with no
// DialContext. Dial signals the started channel — proving it was invoked —
// then blocks forever, so any regression that calls it is immediately
// observable and strands a permanently blocked goroutine. The deadline-bound
// path must reject such a dialer outright instead of ever calling Dial or
// spawning a goroutine around it.
type dialOnlyDialer struct {
	started chan struct{}
}

func (d dialOnlyDialer) Dial(network, addr string) (net.Conn, error) {
	close(d.started)
	<-make(chan struct{})
	return nil, errors.New("dialOnlyDialer.Dial must not return")
}

// TestDeadlineBoundDialContextTimeoutDoesNotLeakGoroutine drives the
// deadline-bound dial path with a context-aware dialer whose DialContext
// blocks until the context deadline fires. The dial must return once the
// timeout elapses and must not strand a permanently blocked goroutine: the
// blocked DialContext call runs on the tracked goroutine (no extra goroutine
// is spawned), and the WithTimeout context guarantees it is cancelled, so the
// goroutine exits. A regression that reintroduces an uncancellable spawned
// goroutine trips the select+time.After guard (dial never returns) or the
// NumGoroutine recount (a goroutine stays blocked past the readjustment
// window).
func TestDeadlineBoundDialContextTimeoutDoesNotLeakGoroutine(t *testing.T) {
	d := &deadlineBoundDialer{base: ctxBlockingDialer{}, timeout: 20 * time.Millisecond}

	before := runtime.NumGoroutine()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := d.Dial("tcp", "127.0.0.1:1")
		if err == nil {
			t.Error("deadline-bound dial with a blocking DialContext must fail on timeout")
		}
		if conn != nil {
			t.Error("deadline-bound dial returned a non-nil conn on timeout")
		}
	}()

	// Fail fast instead of hanging the suite if the dial never returns.
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadline-bound dial never returned after timeout — blocked dial goroutine leaked")
	}

	// The blocked DialContext goroutine has exited once the dial returned;
	// recount after a readjustment window to confirm nothing stays behind.
	waitUntil(t, time.Second, func() bool {
		runtime.Gosched()
		return runtime.NumGoroutine() <= before
	})
}

// TestDeadlineBoundDialRejectsDialOnlyDialer ensures a custom dialer exposing
// only Dial (no DialContext) is rejected with the documented error and that
// the rejection spawns no goroutine.
//
// The stub's Dial signals the started channel and then blocks forever, so the
// test proves by construction that Dial was never invoked: (a) the rejection
// must return promptly within the 1s guard — a regression that calls Dial
// synchronously blocks the dial goroutine (started fires / the timeout trips),
// and one that spawns a goroutine around Dial trips the started case while
// this select is open or the settle poll below; (b) the started channel must
// stay unclosed across the whole window; (c) the goroutine count must settle
// back at or below the baseline, since a leaked dial goroutine blocks forever
// inside the stub.
func TestDeadlineBoundDialRejectsDialOnlyBeforeCalling(t *testing.T) {
	started := make(chan struct{})
	d := &deadlineBoundDialer{
		base:    dialOnlyDialer{started: started},
		timeout: 50 * time.Millisecond,
	}

	before := runtime.NumGoroutine()

	done := make(chan error, 1)
	go func() {
		conn, err := d.Dial("tcp", "127.0.0.1:1")
		if conn != nil {
			t.Error("rejection returned a non-nil conn")
		}
		done <- err
	}()

	// (a) The rejection must return within the 1s guard, and (b) it must
	// return without the stub's started signal ever firing.
	select {
	case err := <-done:
		const wantErr = "deadline-bound WebSocket connect requires a context-aware dialer implementing DialContext"
		if err == nil {
			t.Fatal("deadline-bound dial must reject a Dial-only dialer")
		}
		if err.Error() != wantErr {
			t.Fatalf("error = %q, want %q", err.Error(), wantErr)
		}
	case <-started:
		t.Fatal("dialOnlyDialer.Dial was invoked — the rejection must precede any dial attempt")
	case <-time.After(time.Second):
		t.Fatal("deadline-bound dial never returned within 1s — regression blocking on the Dial-only dialer")
	}

	// (b) continued: poll a settle window so a regression that spawned a dial
	// goroutine has a chance to signal before we conclude it never fired.
	select {
	case <-started:
		t.Fatal("dialOnlyDialer.Dial was invoked after the rejection returned")
	case <-time.After(200 * time.Millisecond):
	}

	// (c) No goroutine was launched: the count settles back at or below the
	// baseline. A leaked dial goroutine is stuck in the stub's block-forever
	// wait and keeps the count elevated past the readjustment window.
	waitUntil(t, time.Second, func() bool {
		runtime.Gosched()
		return runtime.NumGoroutine() <= before
	})
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}

	if !cond() {
		t.Fatalf("condition not met within %v", timeout)
	}
}
