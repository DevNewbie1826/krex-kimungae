package ws_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/ws"
	"github.com/lxzan/gws"
)

type delayedDeadlineDialer struct {
	delay         time.Duration
	ignoreContext bool
}

func (d *delayedDeadlineDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial must not be called when DialContext is available")
}

func (d *delayedDeadlineDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	dialCtx := ctx
	if d.delay > 0 {
		if d.ignoreContext {
			time.Sleep(d.delay)
			dialCtx = context.Background()
		} else {
			timer := time.NewTimer(d.delay)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	var nd net.Dialer
	return nd.DialContext(dialCtx, network, addr)
}

// The deadline must cover dial, TLS, and the WebSocket handshake as one
// absolute budget instead of being applied separately to dial and handshake.
func TestConnectContextDeadlineBoundsDialAndHandshakeTogether(t *testing.T) {
	tests := []struct {
		name   string
		useTLS bool
	}{
		{name: "plain ws"},
		{name: "tls wss", useTLS: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requestSeen := make(chan struct{})
			release := make(chan struct{})
			var seenOnce sync.Once
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seenOnce.Do(func() { close(requestSeen) })
				<-release
			})
			var server *httptest.Server
			if tc.useTLS {
				server = httptest.NewTLSServer(handler)
			} else {
				server = httptest.NewServer(handler)
			}
			wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
			options := []ws.Option{
				ws.WithErrorFunc(func(error) {}),
				ws.WithClientOptionMutator(func(option *gws.ClientOption) {
					option.NewDialer = func() (gws.Dialer, error) {
						return &delayedDeadlineDialer{delay: 200 * time.Millisecond}, nil
					}
					if tc.useTLS {
						// Local test server certificate only.
						option.TlsConfig = &tls.Config{InsecureSkipVerify: true}
					}
				}),
			}
			client := ws.NewBaseWsClient(wsURL, options...)
			var releaseOnce sync.Once
			t.Cleanup(func() {
				releaseOnce.Do(func() { close(release) })
				server.Close()
				_ = client.Disconnect()
			})

			const deadline = 400 * time.Millisecond
			start := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), deadline)
			defer cancel()
			errCh := make(chan error, 1)
			go func() { errCh <- client.ConnectContext(ctx) }()

			select {
			case err := <-errCh:
				elapsed := time.Since(start)
				if elapsed > deadline+150*time.Millisecond {
					t.Fatalf("ConnectContext took %v with %v deadline; dial and handshake must share one absolute deadline", elapsed, deadline)
				}
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("ConnectContext() error = %v, want %v", err, context.DeadlineExceeded)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("ConnectContext did not return after the deadline")
			}
			select {
			case <-requestSeen:
			case <-time.After(time.Second):
				t.Fatal("server did not receive the WebSocket upgrade request")
			}
		})
	}
}

// If a slow dial returns a connection after the absolute deadline has already
// passed, ConnectContext must fail promptly instead of starting a handshake.
func TestConnectContextDeadlineExceededWhenSlowDialReturnsAfterDeadline(t *testing.T) {
	release := make(chan struct{})
	var handlerCalled atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled.Store(true)
		<-release
	}))
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		server.Close()
	})

	client := ws.NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		ws.WithErrorFunc(func(error) {}),
		ws.WithClientOptionMutator(func(option *gws.ClientOption) {
			option.NewDialer = func() (gws.Dialer, error) {
				return &delayedDeadlineDialer{delay: 320 * time.Millisecond, ignoreContext: true}, nil
			}
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	const deadline = 300 * time.Millisecond
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	err := client.ConnectContext(ctx)
	elapsed := time.Since(start)
	if elapsed > deadline+150*time.Millisecond {
		t.Fatalf("ConnectContext took %v after a slow dial returned past the %v deadline", elapsed, deadline)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ConnectContext() error = %v, want %v", err, context.DeadlineExceeded)
	}
	if handlerCalled.Load() {
		t.Fatal("handshake must not start after the deadline already passed")
	}
}

type deadlineCancelDialer struct {
	started       chan struct{}
	startOnce     sync.Once
	release       chan struct{}
	dialErr       chan error
	ignoreContext bool
}

func (d *deadlineCancelDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial must not be called when DialContext is available")
}

func (d *deadlineCancelDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	d.startOnce.Do(func() { close(d.started) })
	if d.ignoreContext {
		<-d.release
		d.recordDialErr(ctx.Err())
		return nil, errors.New("dial refused")
	}
	select {
	case <-ctx.Done():
		err := ctx.Err()
		d.recordDialErr(err)
		return nil, err
	case <-d.release:
		d.recordDialErr(ctx.Err())
		return nil, errors.New("dial refused")
	}
}

func (d *deadlineCancelDialer) recordDialErr(err error) {
	if d.dialErr == nil {
		return
	}
	select {
	case d.dialErr <- err:
	default:
	}
}

// Early cancellation of a deadline-bearing context must abort an in-progress
// WebSocket upgrade handshake promptly and return context.Canceled instead of
// blocking until the deadline.
func TestConnectContextDeadlineCancelDuringHandshakeAbortsOnCancel(t *testing.T) {
	tests := []struct {
		name         string
		useTLS       bool
		withDeadline bool
	}{
		{name: "with timeout plain ws"},
		{name: "with deadline tls wss", useTLS: true, withDeadline: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requestSeen := make(chan struct{})
			release := make(chan struct{})
			var seenOnce sync.Once
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seenOnce.Do(func() { close(requestSeen) })
				<-release
			})
			var server *httptest.Server
			if tc.useTLS {
				server = httptest.NewTLSServer(handler)
			} else {
				server = httptest.NewServer(handler)
			}
			wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
			options := []ws.Option{ws.WithErrorFunc(func(error) {})}
			if tc.useTLS {
				options = append(options, ws.WithClientOptionMutator(func(option *gws.ClientOption) {
					// Local test server certificate only.
					option.TlsConfig = &tls.Config{InsecureSkipVerify: true}
				}))
			}
			client := ws.NewBaseWsClient(wsURL, options...)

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
			var releaseOnce sync.Once
			t.Cleanup(func() {
				cancel()
				releaseOnce.Do(func() { close(release) })
				server.Close()
				select {
				case <-connectDone:
				case <-time.After(2 * time.Second):
				}
				_ = client.Disconnect()
			})

			go func() {
				defer close(connectDone)
				errCh <- client.ConnectContext(ctx)
			}()

			select {
			case <-requestSeen:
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
		})
	}
}

// Early cancellation of a deadline-bearing context must abort an in-progress
// blocking dial promptly and propagate context.Canceled into DialContext.
func TestConnectContextDeadlineCancelDuringBlockingDial(t *testing.T) {
	tests := []struct {
		name         string
		withDeadline bool
	}{
		{name: "with timeout"},
		{name: "with deadline", withDeadline: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dialer := &deadlineCancelDialer{
				started: make(chan struct{}),
				release: make(chan struct{}),
				dialErr: make(chan error, 1),
			}
			client := ws.NewBaseWsClient("ws://127.0.0.1:1",
				ws.WithErrorFunc(func(error) {}),
				ws.WithClientOptionMutator(func(option *gws.ClientOption) {
					option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
				}),
			)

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
			var releaseOnce sync.Once
			t.Cleanup(func() {
				cancel()
				releaseOnce.Do(func() { close(dialer.release) })
				select {
				case <-connectDone:
				case <-time.After(2 * time.Second):
				}
				_ = client.Disconnect()
			})

			go func() {
				defer close(connectDone)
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
				t.Fatalf("ConnectContext still blocked %v after cancel during dial", time.Since(canceledAt))
			}
			select {
			case got := <-dialer.dialErr:
				if !errors.Is(got, context.Canceled) {
					t.Fatalf("DialContext ctx.Err() = %v, want %v", got, context.Canceled)
				}
			default:
				t.Fatal("DialContext did not record its context error")
			}
		})
	}
}

// A dial error returned after the caller canceled a deadline-bearing context
// must map to context.Canceled even if the deadline also elapsed.
func TestConnectContextDeadlineCancelWinsOverDialErrorAfterDeadline(t *testing.T) {
	dialer := &deadlineCancelDialer{
		started:       make(chan struct{}),
		release:       make(chan struct{}),
		dialErr:       make(chan error, 1),
		ignoreContext: true,
	}
	client := ws.NewBaseWsClient("ws://127.0.0.1:1",
		ws.WithErrorFunc(func(error) {}),
		ws.WithClientOptionMutator(func(option *gws.ClientOption) {
			option.NewDialer = func() (gws.Dialer, error) { return dialer, nil }
		}),
	)
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(dialer.release) })
		_ = client.Disconnect()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("test context must have a deadline")
	}
	connectDone := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		defer close(connectDone)
		errCh <- client.ConnectContext(ctx)
	}()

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
	releaseOnce.Do(func() { close(dialer.release) })

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ConnectContext() error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("ConnectContext did not return after dial error")
	}
	<-connectDone
}
