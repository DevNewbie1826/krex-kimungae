package ws_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/ws"
	"github.com/lxzan/gws"
)

func TestWSSHandshakeResponseHeaderLimit(t *testing.T) {
	const (
		padChunkBytes = 1 << 20
		padChunks     = 8
	)
	pad := []byte(strings.Repeat("b", padChunkBytes))

	var mu sync.Mutex
	var conns []net.Conn
	var wg sync.WaitGroup
	closed := false
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		wg.Add(1)
		mu.Unlock()
		defer wg.Done()

		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			return
		}
		mu.Lock()
		conns = append(conns, conn)
		mu.Unlock()
		defer conn.Close()

		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := conn.Write([]byte("HTTP/1.1 503 Service Unavailable\r\nX-Pad: ")); err != nil {
			return
		}
		for range padChunks {
			if _, err := conn.Write(pad); err != nil {
				return
			}
		}
		_, _ = conn.Write([]byte("\r\nContent-Length: 0\r\n\r\n"))
	}))
	srv.EnableHTTP2 = false
	srv.StartTLS()

	client := ws.NewBaseWsClient("wss"+strings.TrimPrefix(srv.URL, "https"),
		ws.WithErrorFunc(func(error) {}),
		ws.WithClientOptionMutator(func(o *gws.ClientOption) {
			o.TlsConfig = wssTLSConfig(srv)
		}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
		mu.Lock()
		closed = true
		for _, conn := range conns {
			_ = conn.Close()
		}
		mu.Unlock()
		srv.Close()
		wg.Wait()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := client.ConnectContext(ctx)
	runtime.ReadMemStats(&after)
	alloc := after.TotalAlloc - before.TotalAlloc

	t.Logf("ConnectContext allocated %d bytes (%.1f MiB), err=%v", alloc, float64(alloc)/(1<<20), err)
	if err == nil {
		t.Fatal("ConnectContext() succeeded, want handshake header limit error")
	}
	if alloc >= reproAllocLimit {
		t.Fatalf("ConnectContext() allocated %d bytes (%.1f MiB), want < %d bytes", alloc, float64(alloc)/(1<<20), reproAllocLimit)
	}
	if strings.Contains(err.Error(), "bbbbbbbb") {
		t.Fatal("ConnectContext() error contains response header content")
	}
	if !strings.Contains(err.Error(), "handshake response header exceeds") {
		t.Fatalf("ConnectContext() error = %v, want handshake response header limit error", err)
	}
}

type wssMessageHandler struct {
	gws.BuiltinEventHandler
	received chan int
}

func (h *wssMessageHandler) OnMessage(c *gws.Conn, msg *gws.Message) {
	payload := append([]byte(nil), msg.Bytes()...)
	_ = msg.Close()
	select {
	case h.received <- len(payload):
	default:
	}
	_ = c.WriteMessage(gws.OpcodeText, payload)
}

func TestWSSNormalHandshakeAndLargeMessage(t *testing.T) {
	handler := &wssMessageHandler{received: make(chan int, 1)}
	received := make(chan int, 1)
	upgrader := gws.NewUpgrader(handler, nil)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		conn.ReadLoop()
	}))
	srv.EnableHTTP2 = false
	srv.StartTLS()
	t.Cleanup(srv.Close)

	client := ws.NewBaseWsClient("wss"+strings.TrimPrefix(srv.URL, "https"),
		ws.WithPingInterval(3600),
		ws.WithErrorFunc(func(error) {}),
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			if ev.Buffer == nil {
				return
			}
			select {
			case received <- ev.Buffer.Len():
			default:
			}
		}),
		ws.WithClientOptionMutator(func(o *gws.ClientOption) {
			o.TlsConfig = wssTLSConfig(srv)
		}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.ConnectContext(ctx); err != nil {
		t.Fatalf("ConnectContext() error = %v", err)
	}

	payload := bytes.Repeat([]byte("x"), 2<<20)
	if err := client.Send(payload); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	select {
	case n := <-handler.received:
		if n != len(payload) {
			t.Fatalf("server received %d bytes, want %d", n, len(payload))
		}
	case <-ctx.Done():
		t.Fatal("server did not receive the large message")
	}
	select {
	case n := <-received:
		if n != len(payload) {
			t.Fatalf("client received %d bytes, want %d", n, len(payload))
		}
	case <-ctx.Done():
		t.Fatal("client did not receive the echoed large message")
	}
}

func wssTLSConfig(srv *httptest.Server) *tls.Config {
	cfg := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	cfg.NextProtos = []string{"http/1.1"}
	return cfg
}
