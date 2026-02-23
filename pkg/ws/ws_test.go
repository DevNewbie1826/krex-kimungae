package ws

import (
	"context"
	"errors"
	"net"
	"net/http"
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

	select {
	case _, ok := <-client.eventQueue:
		if ok {
			t.Fatal("eventQueue must be closed")
		}
	default:
		t.Fatal("eventQueue should be closed immediately")
	}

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
