package ws

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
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
			base := unwrapDeadlineDialer(dialer)
			nd, ok := base.(*net.Dialer)
			if !ok {
				t.Fatalf("dialer type = %T, want *net.Dialer", base)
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
			base := unwrapDeadlineDialer(dialer)
			nd, ok := base.(*net.Dialer)
			if !ok {
				t.Fatalf("dialer type = %T, want *net.Dialer", base)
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

type deadlineRecordingConn struct {
	net.Conn
	lastDeadline time.Time
}

func (c *deadlineRecordingConn) SetDeadline(t time.Time) error {
	c.lastDeadline = t
	return c.Conn.SetDeadline(t)
}

type slowPipeDialer struct {
	delay  time.Duration
	client *deadlineRecordingConn
	server net.Conn
}

func (d *slowPipeDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("slowPipeDialer.Dial must not be called")
}

func (d *slowPipeDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	timer := time.NewTimer(d.delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		client, server := net.Pipe()
		d.client = &deadlineRecordingConn{Conn: client}
		d.server = server
		return d.client, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestConnectContextDeadlineReclampsHandshakeTimeoutAfterSlowDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dialer := &slowPipeDialer{delay: 200 * time.Millisecond}
		client := NewBaseWsClient("ws://example.invalid", WithClientOptionMutator(func(option *gws.ClientOption) {
			option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
		}))
		t.Cleanup(func() {
			if dialer.server != nil {
				_ = dialer.server.Close()
			}
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.reconnectEnabled.Store(false)
		wantErr := errors.New("dial failed after inspection")

		const deadlineBudget = 300 * time.Millisecond
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(deadlineBudget))
		defer cancel()
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("test context must have a deadline")
		}

		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			dialerOption, err := option.NewDialer()
			if err != nil {
				t.Fatalf("NewDialer() error = %v", err)
			}
			conn, err := dialerOption.Dial("tcp", "127.0.0.1:1")
			if err != nil {
				t.Fatalf("Dial() error = %v", err)
			}
			defer conn.Close()

			if option.HandshakeTimeout <= 0 || option.HandshakeTimeout > 100*time.Millisecond {
				t.Fatalf("HandshakeTimeout = %v after 200ms dial with %v deadline, want <= %v", option.HandshakeTimeout, deadlineBudget, 100*time.Millisecond)
			}
			if err := conn.SetDeadline(time.Now().Add(time.Hour)); err != nil {
				t.Fatalf("SetDeadline() error = %v", err)
			}
			if !dialer.client.lastDeadline.Equal(deadline) {
				t.Fatalf("SetDeadline after slow dial = %v, want capped at %v", dialer.client.lastDeadline, deadline)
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

func unwrapDeadlineDialer(dialer gws.Dialer) gws.Dialer {
	if d, ok := dialer.(*deadlineBoundDialer); ok {
		return d.base
	}
	return dialer
}

func TestConnectContextDeadlineConnectionSurvivesAfterDeadline(t *testing.T) {
	handler := &cancelableMessageHandler{messages: make(chan string, 1)}
	upgrader := gws.NewUpgrader(handler, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		defer conn.NetConn().Close()
		conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws" + strings.TrimPrefix(server.URL, "http"))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := client.ConnectContext(ctx); err != nil {
		t.Fatalf("ConnectContext() error = %v", err)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("test context must have a deadline")
	}
	timer := time.NewTimer(time.Until(deadline) + 50*time.Millisecond)
	defer timer.Stop()
	<-timer.C

	if err := client.Send([]byte("alive")); err != nil {
		t.Fatalf("Send() after connect deadline error = %v", err)
	}
	select {
	case got := <-handler.messages:
		if got != "alive" {
			t.Fatalf("server received %q, want %q", got, "alive")
		}
	case <-time.After(time.Second):
		t.Fatal("connection must stay alive after the connect deadline passes")
	}
}

type cancelableBlockingDialer struct {
	started chan struct{}
	exited  chan struct{}
}

func (d *cancelableBlockingDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial must not be called when DialContext is available")
}

func (d *cancelableBlockingDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	close(d.started)
	<-ctx.Done()
	close(d.exited)
	return nil, ctx.Err()
}

type delayedUpgradeServer struct {
	server      *httptest.Server
	requestSeen chan struct{}
	release     chan struct{}
	requestOnce sync.Once
	releaseOnce sync.Once
}

func newDelayedUpgradeServer(useTLS bool) *delayedUpgradeServer {
	d := &delayedUpgradeServer{
		requestSeen: make(chan struct{}),
		release:     make(chan struct{}),
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.requestOnce.Do(func() { close(d.requestSeen) })
		<-d.release
	})
	if useTLS {
		d.server = httptest.NewTLSServer(handler)
	} else {
		d.server = httptest.NewServer(handler)
	}
	return d
}

func (d *delayedUpgradeServer) url() string {
	if strings.HasPrefix(d.server.URL, "https://") {
		return "wss://" + strings.TrimPrefix(d.server.URL, "https://")
	}
	return "ws://" + strings.TrimPrefix(d.server.URL, "http://")
}

func (d *delayedUpgradeServer) close() {
	d.releaseOnce.Do(func() { close(d.release) })
	d.server.Close()
}

type cancelableMessageHandler struct {
	gws.BuiltinEventHandler
	messages chan string
}

func (h *cancelableMessageHandler) OnMessage(_ *gws.Conn, message *gws.Message) {
	defer message.Close()
	h.messages <- string(message.Bytes())
}

type dialOnlyProxyDialer struct{}

func (dialOnlyProxyDialer) Dial(network, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.Dial(network, addr)
}

func waitForGoroutinesAtMost(t *testing.T, limit int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if runtime.NumGoroutine() <= limit {
			return
		}
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			buf = buf[:runtime.Stack(buf, true)]
			t.Fatalf("goroutines did not settle to %d (now %d):\n%s", limit, runtime.NumGoroutine(), buf)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestConnectContextCancelableDialCancelNoGoroutineLeak(t *testing.T) {
	baseline := runtime.NumGoroutine()
	dialer := &cancelableBlockingDialer{
		started: make(chan struct{}),
		exited:  make(chan struct{}),
	}
	reported := make(chan error, 1)
	client := NewBaseWsClient("ws://127.0.0.1:1",
		WithErrorFunc(func(err error) { reported <- err }),
		WithClientOptionMutator(func(option *gws.ClientOption) {
			option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
		}),
	)
	client.reconnectEnabled.Store(false)
	ctx, cancel := context.WithCancel(context.Background())
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			cancel()
			if err := client.Disconnect(); err != nil {
				t.Errorf("Disconnect() error = %v", err)
			}
		})
	}
	t.Cleanup(cleanup)

	errCh := make(chan error, 1)
	go func() {
		errCh <- client.ConnectContext(ctx)
	}()

	select {
	case <-dialer.started:
	case <-time.After(time.Second):
		t.Fatal("DialContext was not invoked")
	}
	canceledAt := time.Now()
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
		}
		if elapsed := time.Since(canceledAt); elapsed > time.Second {
			t.Fatalf("ConnectContext took %v to return after cancel; want <= 1s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("ConnectContext did not return after cancel during dial")
	}
	select {
	case <-dialer.exited:
	default:
		t.Fatal("DialContext did not observe cancellation")
	}
	select {
	case got := <-reported:
		if !errors.Is(got, context.Canceled) {
			t.Fatalf("error callback = %v, want %v", got, context.Canceled)
		}
	default:
		t.Fatal("error callback was not invoked")
	}
	if client.isConnected.Load() || client.currentConn() != nil {
		t.Fatal("canceled connect must not install a connection")
	}

	cleanup()
	waitForGoroutinesAtMost(t, baseline)
}

func TestConnectContextCancelableHandshakeCancelNoGoroutineLeak(t *testing.T) {
	tests := []struct {
		name   string
		useTLS bool
	}{
		{name: "plain ws"},
		{name: "tls wss", useTLS: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			baseline := runtime.NumGoroutine()
			server := newDelayedUpgradeServer(tc.useTLS)
			options := []Option{WithErrorFunc(func(error) {})}
			if tc.useTLS {
				options = append(options, WithClientOptionMutator(func(option *gws.ClientOption) {
					// Local test server certificate only.
					option.TlsConfig = &tls.Config{InsecureSkipVerify: true}
				}))
			}
			client := NewBaseWsClient(server.url(), options...)
			client.reconnectEnabled.Store(false)
			ctx, cancel := context.WithCancel(context.Background())
			connectDone := make(chan struct{})
			errCh := make(chan error, 1)
			var cleanupOnce sync.Once
			cleanup := func() {
				cleanupOnce.Do(func() {
					cancel()
					server.close()
					select {
					case <-connectDone:
					case <-time.After(2 * time.Second):
						t.Error("ConnectContext did not finish during cleanup")
					}
					if err := client.Disconnect(); err != nil {
						t.Errorf("Disconnect() error = %v", err)
					}
				})
			}
			t.Cleanup(cleanup)

			go func() {
				defer close(connectDone)
				errCh <- client.ConnectContext(ctx)
			}()

			select {
			case <-server.requestSeen:
			case <-time.After(2 * time.Second):
				t.Fatal("server did not receive the WebSocket upgrade request")
			}
			canceledAt := time.Now()
			cancel()

			select {
			case err := <-errCh:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
				}
				if elapsed := time.Since(canceledAt); elapsed > time.Second {
					t.Fatalf("ConnectContext took %v to return after cancel; want <= 1s", elapsed)
				}
			case <-time.After(time.Second):
				t.Fatal("ConnectContext did not return after cancel during handshake")
			}
			if client.isConnected.Load() || client.currentConn() != nil {
				t.Fatal("canceled connect must not install a connection")
			}

			cleanup()
			waitForGoroutinesAtMost(t, baseline)
		})
	}
}

func TestConnectContextCancelableTLSConnectRemainsAliveAfterCancel(t *testing.T) {
	handler := &cancelableMessageHandler{messages: make(chan string, 1)}
	upgrader := gws.NewUpgrader(handler, nil)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		defer conn.NetConn().Close()
		conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("wss"+strings.TrimPrefix(server.URL, "https"),
		WithClientOptionMutator(func(option *gws.ClientOption) {
			// Local test server certificate only.
			option.TlsConfig = &tls.Config{InsecureSkipVerify: true}
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	if err := client.ConnectContext(ctx); err != nil {
		t.Fatalf("ConnectContext() error = %v", err)
	}
	cancel()

	if err := client.Send([]byte("alive")); err != nil {
		t.Fatalf("Send() after connect context cancel error = %v", err)
	}
	select {
	case got := <-handler.messages:
		if got != "alive" {
			t.Fatalf("server received %q, want %q", got, "alive")
		}
	case <-time.After(time.Second):
		t.Fatal("connection must stay alive after the connect context is canceled")
	}
}

func TestConnectContextCancelableLegacyDialerCompatibility(t *testing.T) {
	handler := &cancelableMessageHandler{messages: make(chan string, 1)}
	upgrader := gws.NewUpgrader(handler, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		defer conn.NetConn().Close()
		conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithClientOptionMutator(func(option *gws.ClientOption) {
			option.HandshakeTimeout = 11 * time.Second
			option.NewDialer = func() (gws.Dialer, error) { return dialOnlyProxyDialer{}, nil }
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := client.ConnectContext(ctx); err != nil {
		t.Fatalf("ConnectContext() error = %v", err)
	}
	if err := client.Send([]byte("proxy")); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	select {
	case got := <-handler.messages:
		if got != "proxy" {
			t.Fatalf("server received %q, want %q", got, "proxy")
		}
	case <-time.After(time.Second):
		t.Fatal("legacy Dial-only dialer connection did not deliver a message")
	}
}

func TestConnectContextCancelableOptionCompatibility(t *testing.T) {
	const wantHandshake = 11 * time.Second
	wantErr := errors.New("dial failed")
	client := NewBaseWsClient("ws://example.invalid",
		WithClientOptionMutator(func(option *gws.ClientOption) {
			option.HandshakeTimeout = wantHandshake
			option.NewDialer = func() (gws.Dialer, error) {
				return &net.Dialer{Timeout: 9 * time.Second}, nil
			}
		}),
	)
	client.reconnectEnabled.Store(false)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		if option.HandshakeTimeout != wantHandshake {
			t.Fatalf("HandshakeTimeout = %v, want %v", option.HandshakeTimeout, wantHandshake)
		}
		dialer, err := option.NewDialer()
		if err != nil {
			t.Fatalf("NewDialer() error = %v", err)
		}
		if dialer == nil {
			t.Fatal("NewDialer() returned a nil dialer")
		}
		return nil, nil, wantErr
	}

	err := client.ConnectContext(ctx)
	if !errors.Is(err, wantErr) {
		t.Fatalf("ConnectContext() error = %v, want %v", err, wantErr)
	}
}

func TestConnectContextBackgroundAndNilDoNotWrapOption(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{name: "background", ctx: context.Background()},
		{name: "todo", ctx: context.TODO()},
		{name: "nil", ctx: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const wantHandshake = 11 * time.Second
			const wantDial = 9 * time.Second
			wantErr := errors.New("dial failed")
			client := NewBaseWsClient("ws://example.invalid",
				WithClientOptionMutator(func(option *gws.ClientOption) {
					option.HandshakeTimeout = wantHandshake
					option.NewDialer = func() (gws.Dialer, error) {
						return &net.Dialer{Timeout: wantDial}, nil
					}
				}),
			)
			client.reconnectEnabled.Store(false)
			t.Cleanup(func() {
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect() error = %v", err)
				}
			})

			client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
				if option.HandshakeTimeout != wantHandshake {
					t.Fatalf("HandshakeTimeout = %v, want %v", option.HandshakeTimeout, wantHandshake)
				}
				dialer, err := option.NewDialer()
				if err != nil {
					t.Fatalf("NewDialer() error = %v", err)
				}
				nd, ok := dialer.(*net.Dialer)
				if !ok {
					t.Fatalf("dialer type = %T, want *net.Dialer", dialer)
				}
				if nd.Timeout != wantDial {
					t.Fatalf("dial timeout = %v, want %v", nd.Timeout, wantDial)
				}
				return nil, nil, wantErr
			}

			err := client.ConnectContext(tc.ctx)
			if !errors.Is(err, wantErr) {
				t.Fatalf("ConnectContext() error = %v, want %v", err, wantErr)
			}
		})
	}
}

type deadlineCancelBlockingDialer struct {
	started chan struct{}
	exited  chan struct{}
	dialErr chan error
}

func (d *deadlineCancelBlockingDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial must not be called when DialContext is available")
}

func (d *deadlineCancelBlockingDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	close(d.started)
	<-ctx.Done()
	d.dialErr <- ctx.Err()
	close(d.exited)
	return nil, ctx.Err()
}

type releasedDialErrorDialer struct {
	started chan struct{}
	release chan struct{}
}

func (d *releasedDialErrorDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial must not be called when DialContext is available")
}

func (d *releasedDialErrorDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	close(d.started)
	<-d.release
	return nil, errors.New("dial refused")
}

func TestConnectContextDeadlineCancelHandshakeCancelNoGoroutineLeak(t *testing.T) {
	tests := []struct {
		name         string
		useTLS       bool
		withDeadline bool
	}{
		{name: "plain ws timeout"},
		{name: "tls wss timeout", useTLS: true},
		{name: "plain ws deadline", withDeadline: true},
		{name: "tls wss deadline", useTLS: true, withDeadline: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			baseline := runtime.NumGoroutine()
			server := newDelayedUpgradeServer(tc.useTLS)
			options := []Option{WithErrorFunc(func(error) {})}
			if tc.useTLS {
				options = append(options, WithClientOptionMutator(func(option *gws.ClientOption) {
					// Local test server certificate only.
					option.TlsConfig = &tls.Config{InsecureSkipVerify: true}
				}))
			}
			client := NewBaseWsClient(server.url(), options...)
			client.reconnectEnabled.Store(false)

			var (
				ctx    context.Context
				cancel context.CancelFunc
			)
			if tc.withDeadline {
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(2*time.Second))
			} else {
				ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
			}
			connectDone := make(chan struct{})
			errCh := make(chan error, 1)
			var cleanupOnce sync.Once
			cleanup := func() {
				cleanupOnce.Do(func() {
					cancel()
					server.close()
					select {
					case <-connectDone:
					case <-time.After(2 * time.Second):
						t.Error("ConnectContext did not finish during cleanup")
					}
					if err := client.Disconnect(); err != nil {
						t.Errorf("Disconnect() error = %v", err)
					}
				})
			}
			t.Cleanup(cleanup)

			go func() {
				defer close(connectDone)
				errCh <- client.ConnectContext(ctx)
			}()

			select {
			case <-server.requestSeen:
			case <-time.After(2 * time.Second):
				t.Fatal("server did not receive the WebSocket upgrade request")
			}
			canceledAt := time.Now()
			cancel()

			select {
			case err := <-errCh:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
				}
				if elapsed := time.Since(canceledAt); elapsed > time.Second {
					t.Fatalf("ConnectContext took %v to return after cancel; want <= 1s", elapsed)
				}
			case <-time.After(time.Second):
				t.Fatalf("ConnectContext still blocked %v after cancel with deadline ctx", time.Since(canceledAt))
			}
			if client.isConnected.Load() || client.currentConn() != nil {
				t.Fatal("canceled connect must not install a connection")
			}

			cleanup()
			waitForGoroutinesAtMost(t, baseline)
		})
	}
}

func TestConnectContextDeadlineCancelDuringDialNoGoroutineLeak(t *testing.T) {
	tests := []struct {
		name         string
		withDeadline bool
	}{
		{name: "with timeout"},
		{name: "with deadline", withDeadline: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			baseline := runtime.NumGoroutine()
			dialer := &deadlineCancelBlockingDialer{
				started: make(chan struct{}),
				exited:  make(chan struct{}),
				dialErr: make(chan error, 1),
			}
			reported := make(chan error, 1)
			client := NewBaseWsClient("ws://127.0.0.1:1",
				WithErrorFunc(func(err error) { reported <- err }),
				WithClientOptionMutator(func(option *gws.ClientOption) {
					option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
				}),
			)
			client.reconnectEnabled.Store(false)
			var (
				ctx    context.Context
				cancel context.CancelFunc
			)
			if tc.withDeadline {
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(2*time.Second))
			} else {
				ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
			}
			var cleanupOnce sync.Once
			cleanup := func() {
				cleanupOnce.Do(func() {
					cancel()
					if err := client.Disconnect(); err != nil {
						t.Errorf("Disconnect() error = %v", err)
					}
				})
			}
			t.Cleanup(cleanup)

			errCh := make(chan error, 1)
			go func() {
				errCh <- client.ConnectContext(ctx)
			}()

			select {
			case <-dialer.started:
			case <-time.After(time.Second):
				t.Fatal("DialContext was not invoked")
			}
			canceledAt := time.Now()
			cancel()

			select {
			case err := <-errCh:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
				}
				if elapsed := time.Since(canceledAt); elapsed > time.Second {
					t.Fatalf("ConnectContext took %v to return after cancel; want <= 1s", elapsed)
				}
			case <-time.After(time.Second):
				t.Fatal("ConnectContext did not return after cancel during dial")
			}
			select {
			case <-dialer.exited:
			default:
				t.Fatal("DialContext did not observe cancellation")
			}
			select {
			case got := <-dialer.dialErr:
				if !errors.Is(got, context.Canceled) {
					t.Fatalf("DialContext ctx.Err() = %v, want %v", got, context.Canceled)
				}
			default:
				t.Fatal("DialContext did not record its context error")
			}
			select {
			case got := <-reported:
				if !errors.Is(got, context.Canceled) {
					t.Fatalf("error callback = %v, want %v", got, context.Canceled)
				}
			default:
				t.Fatal("error callback was not invoked")
			}
			if client.isConnected.Load() || client.currentConn() != nil {
				t.Fatal("canceled connect must not install a connection")
			}

			cleanup()
			waitForGoroutinesAtMost(t, baseline)
		})
	}
}

func TestConnectContextDeadlineCancelErrorPrecedence(t *testing.T) {
	t.Run("dial error after cancel and deadline", func(t *testing.T) {
		baseline := runtime.NumGoroutine()
		dialer := &releasedDialErrorDialer{
			started: make(chan struct{}),
			release: make(chan struct{}),
		}
		client := NewBaseWsClient("ws://127.0.0.1:1",
			WithErrorFunc(func(error) {}),
			WithClientOptionMutator(func(option *gws.ClientOption) {
				option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
			}),
		)
		client.reconnectEnabled.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("test context must have a deadline")
		}
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(dialer.release) }) }
		var cleanupOnce sync.Once
		cleanup := func() {
			cleanupOnce.Do(func() {
				release()
				cancel()
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect() error = %v", err)
				}
			})
		}
		t.Cleanup(cleanup)

		errCh := make(chan error, 1)
		go func() { errCh <- client.ConnectContext(ctx) }()
		select {
		case <-dialer.started:
		case <-time.After(time.Second):
			t.Fatal("DialContext was not invoked")
		}
		cancel()
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatalf("ctx.Err() = %v, want %v", ctx.Err(), context.Canceled)
		}
		if wait := time.Until(deadline) + 20*time.Millisecond; wait > 0 {
			time.Sleep(wait)
		}
		release()

		select {
		case err := <-errCh:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
			}
		case <-time.After(time.Second):
			t.Fatal("ConnectContext did not return after dial error")
		}
		if client.isConnected.Load() || client.currentConn() != nil {
			t.Fatal("canceled connect must not install a connection")
		}
		cleanup()
		waitForGoroutinesAtMost(t, baseline)
	})

	t.Run("handshake error after cancel and deadline", func(t *testing.T) {
		baseline := runtime.NumGoroutine()
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(error) {}))
		client.reconnectEnabled.Store(false)
		started := make(chan struct{})
		release := make(chan struct{})
		var releaseOnce sync.Once
		unblock := func() { releaseOnce.Do(func() { close(release) }) }
		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			close(started)
			<-release
			return nil, nil, errors.New("handshake refused")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("test context must have a deadline")
		}
		var cleanupOnce sync.Once
		cleanup := func() {
			cleanupOnce.Do(func() {
				unblock()
				cancel()
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect() error = %v", err)
				}
			})
		}
		t.Cleanup(cleanup)

		errCh := make(chan error, 1)
		go func() { errCh <- client.ConnectContext(ctx) }()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("newClientFunc was not invoked")
		}
		cancel()
		if wait := time.Until(deadline) + 20*time.Millisecond; wait > 0 {
			time.Sleep(wait)
		}
		unblock()

		select {
		case err := <-errCh:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
			}
		case <-time.After(time.Second):
			t.Fatal("ConnectContext did not return after handshake error")
		}
		if client.isConnected.Load() || client.currentConn() != nil {
			t.Fatal("canceled connect must not install a connection")
		}
		cleanup()
		waitForGoroutinesAtMost(t, baseline)
	})

	t.Run("install guard after cancel and deadline", func(t *testing.T) {
		baseline := runtime.NumGoroutine()
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(error) {}))
		client.reconnectEnabled.Store(false)
		started := make(chan struct{})
		release := make(chan struct{})
		var releaseOnce sync.Once
		unblock := func() { releaseOnce.Do(func() { close(release) }) }
		client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
			close(started)
			<-release
			return new(gws.Conn), nil, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("test context must have a deadline")
		}
		var cleanupOnce sync.Once
		cleanup := func() {
			cleanupOnce.Do(func() {
				unblock()
				cancel()
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect() error = %v", err)
				}
			})
		}
		t.Cleanup(cleanup)

		errCh := make(chan error, 1)
		go func() { errCh <- client.ConnectContext(ctx) }()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("newClientFunc was not invoked")
		}
		cancel()
		if wait := time.Until(deadline) + 20*time.Millisecond; wait > 0 {
			time.Sleep(wait)
		}
		unblock()

		select {
		case err := <-errCh:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
			}
		case <-time.After(time.Second):
			t.Fatal("ConnectContext did not return after handshake succeeded past deadline")
		}
		if client.isConnected.Load() || client.currentConn() != nil {
			t.Fatal("canceled connect must not install a connection")
		}
		cleanup()
		waitForGoroutinesAtMost(t, baseline)
	})

	t.Run("deadline expiry without cancel", func(t *testing.T) {
		baseline := runtime.NumGoroutine()
		dialer := &deadlineCancelBlockingDialer{
			started: make(chan struct{}),
			exited:  make(chan struct{}),
			dialErr: make(chan error, 1),
		}
		client := NewBaseWsClient("ws://127.0.0.1:1",
			WithErrorFunc(func(error) {}),
			WithClientOptionMutator(func(option *gws.ClientOption) {
				option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
			}),
		)
		client.reconnectEnabled.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		var cleanupOnce sync.Once
		cleanup := func() {
			cleanupOnce.Do(func() {
				cancel()
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect() error = %v", err)
				}
			})
		}
		t.Cleanup(cleanup)

		err := client.ConnectContext(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, context.DeadlineExceeded)
		}
		select {
		case got := <-dialer.dialErr:
			if !errors.Is(got, context.DeadlineExceeded) {
				t.Fatalf("DialContext ctx.Err() = %v, want %v", got, context.DeadlineExceeded)
			}
		default:
			t.Fatal("DialContext did not record its context error")
		}
		if client.isConnected.Load() || client.currentConn() != nil {
			t.Fatal("failed connect must not install a connection")
		}
		cleanup()
		waitForGoroutinesAtMost(t, baseline)
	})
}
