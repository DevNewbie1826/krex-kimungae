package ws

import (
	"bytes"
	"context"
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

type tcpRegressionHandler struct {
	gws.BuiltinEventHandler
	first         atomic.Pointer[gws.Conn]
	accepted      chan *gws.Conn
	subscriptions chan *gws.Conn
	closes        chan error
	stall         bool
	release       chan struct{}
}

func (h *tcpRegressionHandler) OnOpen(c *gws.Conn) {
	h.first.CompareAndSwap(nil, c)
	h.accepted <- c
}

func (h *tcpRegressionHandler) OnMessage(c *gws.Conn, m *gws.Message) {
	subscription := bytes.Equal(m.Bytes(), []byte("SUB"))
	_ = m.Close()
	if subscription {
		h.subscriptions <- c
		if h.stall && c == h.first.Load() {
			// The peer application stops draining TCP after its first SUB.
			<-h.release
		}
	}
}

func (h *tcpRegressionHandler) OnClose(_ *gws.Conn, err error) {
	h.closes <- err
}

type observedTCPWrite struct {
	size     int
	returned chan struct{}
}

type observedTCPConn struct {
	net.Conn
	writes chan observedTCPWrite
}

func (c *observedTCPConn) Write(p []byte) (int, error) {
	if len(p) >= 64<<10 {
		returned := make(chan struct{})
		c.writes <- observedTCPWrite{size: len(p), returned: returned}
		defer close(returned)
	}
	// Observation never replaces the kernel write with a synthetic wait.
	return c.Conn.Write(p)
}

type tcpRegressionFixture struct {
	client  *BaseWsClient
	handler *tcpRegressionHandler
	ctx     context.Context
	mu      sync.Mutex
	sockets []net.Conn
	writes  chan observedTCPWrite
}

func (f *tcpRegressionFixture) Dial(network, addr string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(f.ctx, network, addr)
	if err != nil {
		return nil, err
	}
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("loopback dial did not return TCP")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	f.sockets = append(f.sockets, conn)
	if len(f.sockets) == 1 {
		if err := tcp.SetWriteBuffer(4096); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return &observedTCPConn{Conn: conn, writes: f.writes}, nil
	}
	return conn, nil
}

func newTCPRegressionFixture(t *testing.T, stall bool, options ...Option) *tcpRegressionFixture {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	h := &tcpRegressionHandler{
		accepted:      make(chan *gws.Conn, 64),
		subscriptions: make(chan *gws.Conn, 64),
		closes:        make(chan error, 64),
		stall:         stall,
		release:       make(chan struct{}),
	}
	f := &tcpRegressionFixture{handler: h, ctx: ctx, writes: make(chan observedTCPWrite, 200)}
	up := gws.NewUpgrader(h, &gws.ServerOption{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r)
		if err != nil {
			return
		}
		go conn.ReadLoop()
	}))
	f.client = NewBaseWsClient("ws"+strings.TrimPrefix(srv.URL, "http"),
		append([]Option{
			WithPingInterval(3600), WithPingTimeout(7200),
			WithErrorFunc(func(error) {}),
			WithClientOptionMutator(func(o *gws.ClientOption) {
				o.NewDialer = func() (gws.Dialer, error) { return f, nil }
			}),
		}, options...)...)
	oldTimeout := closeConnTimeout
	closeConnTimeout = 100 * time.Millisecond
	t.Cleanup(func() {
		// Release real sockets before joining shutdown, including on master.
		cancel()
		f.mu.Lock()
		for _, conn := range f.sockets {
			_ = conn.Close()
		}
		f.mu.Unlock()
		close(h.release)
		f.disconnect(t)
		srv.Close()
		closeConnTimeout = oldTimeout
	})
	if err := f.client.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := f.client.Subscribe([]byte("SUB")); err != nil {
		t.Fatal(err)
	}
	first := awaitTCPEvent(t, h.accepted, "initial server connection")
	if got := awaitTCPEvent(t, h.subscriptions, "initial subscription"); got != first {
		t.Fatal("initial subscription arrived on a different connection")
	}
	return f
}

func awaitTCPEvent[T any](t *testing.T, event <-chan T, description string) T {
	t.Helper()
	select {
	case value := <-event:
		return value
	case <-time.After(8 * time.Second):
		t.Fatalf("deadline exceeded waiting for %s", description)
		var zero T
		return zero
	}
}

func (f *tcpRegressionFixture) disconnect(t *testing.T) bool {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f.client.Disconnect() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Disconnect: %v", err)
			return false
		}
		return true
	case <-time.After(3 * time.Second):
		t.Error("Disconnect deadline exceeded after 3s")
		return false
	}
}

func (f *tcpRegressionFixture) stallWriter(t *testing.T) {
	t.Helper()
	// 12.5 MiB exceeds the loopback receive window and the 4 KiB send buffer.
	payload := bytes.Repeat([]byte("x"), 64<<10)
	for range 200 {
		if err := f.client.Send(payload); err != nil {
			t.Fatalf("fill TCP send buffer: %v", err)
		}
	}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case write := <-f.writes:
			parked := time.NewTimer(100 * time.Millisecond)
			select {
			case <-write.returned:
				parked.Stop()
			case <-parked.C:
				select {
				case <-write.returned:
					continue
				default:
				}
				t.Logf("real TCP data write entered: %d bytes; not returned for 100ms", write.size)
				return
			case <-deadline.C:
				parked.Stop()
				t.Fatal("TCP writer stall precondition deadline exceeded")
			}
		case <-deadline.C:
			t.Fatal("no parked TCP data writer observed within 5s")
		}
	}
}

func TestWriteStallForceCloseWatchdog(t *testing.T) {
	f := newTCPRegressionFixture(t, true, WithPingInterval(1), WithPingTimeout(2))
	f.stallWriter(t)

	replayed := awaitTCPEvent(t, f.handler.subscriptions, "remembered subscription on new server connection")
	if replayed == f.handler.first.Load() {
		t.Fatal("remembered subscription was received on the stalled server connection")
	}
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case accepted := <-f.handler.accepted:
			if accepted == replayed {
				t.Log("new server connection accepted and remembered SUB received")
				f.disconnect(t)
				return
			}
		case <-deadline.C:
			t.Fatal("subscription recipient was not observed as a new accepted server connection")
		}
	}
}

func TestDisconnectDuringWriteStall(t *testing.T) {
	f := newTCPRegressionFixture(t, true)
	f.stallWriter(t)
	f.disconnect(t)
}

func TestNormalCloseStillSends1000(t *testing.T) {
	f := newTCPRegressionFixture(t, false)
	if !f.disconnect(t) {
		return
	}
	err := awaitTCPEvent(t, f.handler.closes, "server OnClose")
	var closeFrame *gws.CloseError
	if !errors.As(err, &closeFrame) {
		t.Fatalf("server OnClose received %v, want close frame code 1000", err)
	}
	if closeFrame.Code != 1000 {
		t.Fatalf("server close code = %d, want 1000", closeFrame.Code)
	}
	t.Log("server OnClose received close frame code 1000")
}
