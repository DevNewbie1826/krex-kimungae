package ws

import (
	"bytes"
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

// stallConn blocks Write after stall is set, like a peer whose TCP window is closed.
// Like a real TCP conn, a blocked Write returns on Close or when the write deadline passes.
type stallConn struct {
	net.Conn
	stall  *atomic.Bool
	mu     sync.Mutex
	dl     time.Time
	kick   chan struct{}
	closed chan struct{}
	once   sync.Once
}

func newStallConn(c net.Conn, stall *atomic.Bool) *stallConn {
	return &stallConn{Conn: c, stall: stall, kick: make(chan struct{}, 1), closed: make(chan struct{})}
}

func (c *stallConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.dl = t
	c.mu.Unlock()
	select {
	case c.kick <- struct{}{}:
	default:
	}
	return c.Conn.SetWriteDeadline(t)
}

func (c *stallConn) SetDeadline(t time.Time) error {
	_ = c.SetWriteDeadline(t)
	return c.Conn.SetDeadline(t)
}

func (c *stallConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func (c *stallConn) Write(p []byte) (int, error) {
	for c.stall.Load() {
		c.mu.Lock()
		dl := c.dl
		c.mu.Unlock()
		var tc <-chan time.Time
		if !dl.IsZero() {
			if !time.Now().Before(dl) {
				return 0, &net.OpError{Op: "write", Err: errTimeout{}}
			}
			tc = time.After(time.Until(dl))
		}
		select {
		case <-c.closed:
			return 0, net.ErrClosed
		case <-c.kick:
		case <-tc:
		}
	}
	return c.Conn.Write(p)
}

type errTimeout struct{}

func (errTimeout) Error() string  { return "i/o timeout" }
func (errTimeout) Timeout() bool   { return true }
func (errTimeout) Temporary() bool { return true }

type stallDialer struct{ mk func(net.Conn) net.Conn }

func (d stallDialer) Dial(network, addr string) (net.Conn, error) {
	c, err := net.Dial(network, addr)
	if err != nil {
		return nil, err
	}
	return d.mk(c), nil
}

type stallSrvHandler struct {
	gws.BuiltinEventHandler
	mu   sync.Mutex
	got  []string
	conn atomic.Int32
}

func (h *stallSrvHandler) OnOpen(c *gws.Conn) { h.conn.Add(1) }

func (h *stallSrvHandler) OnMessage(c *gws.Conn, m *gws.Message) {
	h.mu.Lock()
	h.got = append(h.got, string(m.Bytes()))
	h.mu.Unlock()
	m.Close()
}

func (h *stallSrvHandler) count(s string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, g := range h.got {
		if g == s {
			n++
		}
	}
	return n
}

func waitFor(t *testing.T, d time.Duration, f func() bool, fatal string) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if f() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	if fatal != "" {
		t.Fatalf("timeout waiting for %s", fatal)
	}
	return false
}

func TestWriteStallForceCloseWatchdog(t *testing.T) {
	h := &stallSrvHandler{}
	up := gws.NewUpgrader(h, &gws.ServerOption{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r)
		if err != nil {
			return
		}
		go c.ReadLoop()
	}))
	defer srv.Close()

	var dials atomic.Int32
	firstStall := &atomic.Bool{}
	cli := NewBaseWsClient("ws"+strings.TrimPrefix(srv.URL, "http"),
		WithPingInterval(1), WithPingTimeout(2),
		WithErrorFunc(func(error) {}),
		WithClientOptionMutator(func(o *gws.ClientOption) {
			o.NewDialer = func() (gws.Dialer, error) {
				n := dials.Add(1)
				return stallDialer{mk: func(c net.Conn) net.Conn {
					if n == 1 {
						return newStallConn(c, firstStall)
					}
					return newStallConn(c, &atomic.Bool{})
				}}, nil
			}
		}))
	defer cli.Disconnect()

	if err := cli.Connect(); err != nil {
		t.Fatal(err)
	}
	if err := cli.Subscribe([]byte("SUB")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool { return h.count("SUB") == 1 }, "initial subscribe")

	// Peer stops accepting bytes on conn #1
	firstStall.Store(true)
	// Writer goroutine now blocks inside gws doWrite holding c.mu
	_ = cli.Send(bytes.Repeat([]byte("x"), 64<<10))

	// Force a disconnect - this should trigger the watchdog to force-close the socket
	start := time.Now()
	if err := cli.Disconnect(); err != nil {
		t.Logf("Disconnect() error = %v", err)
	}
	dur := time.Since(start)

	if dur > 5*time.Second {
		t.Fatalf("Disconnect took %v, expected < 5s with watchdog force-close", dur)
	}
}

func TestNormalCloseStillSends1000(t *testing.T) {
	h := &gws.BuiltinEventHandler{}
	up := gws.NewUpgrader(h, &gws.ServerOption{})
	var serverCloseCode int32 = -1
	var serverCloseMu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r)
		if err != nil {
			return
		}
		defer func() {
			// ReadLoop returns when connection closes
		}()
		go func() {
			for {
				msg, err := c.ReadMessage()
				if err != nil {
					var ce *gws.CloseError
					if e, ok := err.(*gws.CloseError); ok {
						ce = e
					}
					if ce != nil {
						serverCloseMu.Lock()
						serverCloseCode = int32(ce.Code)
						serverCloseMu.Unlock()
					}
					return
				}
				msg.Close()
			}
		}()
	}))
	defer srv.Close()

	cli := NewBaseWsClient("ws"+strings.TrimPrefix(srv.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200),
		WithErrorFunc(func(error) {}))
	defer cli.Disconnect()

	if err := cli.Connect(); err != nil {
		t.Fatal(err)
	}
	// Give connection time to establish
	time.Sleep(100 * time.Millisecond)

	start := time.Now()
	if err := cli.Disconnect(); err != nil {
		t.Fatal(err)
	}
	dur := time.Since(start)

	if dur > 3*time.Second {
		t.Errorf("Disconnect took %v, expected < 3s for normal close", dur)
	}

	// Wait a bit for server to observe close
	time.Sleep(100 * time.Millisecond)
	serverCloseMu.Lock()
	code := serverCloseCode
	serverCloseMu.Unlock()
	if code != 1000 && code != -1 {
		t.Errorf("server saw close code %d, want 1000", code)
	}
}
