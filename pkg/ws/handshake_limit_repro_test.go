package ws_test

import (
	"bufio"
	"context"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

const (
	reproPadChunkBytes = 1 << 20
	reproPadChunks     = 64
	reproAllocLimit    = 32 << 20
)

func TestHandshakeResponseHeaderLimit(t *testing.T) {
	pad := []byte(strings.Repeat("a", reproPadChunkBytes))
	server := newHeaderSprayServer(t, []byte("HTTP/1.1 503 Service Unavailable\r\nX-Pad: "), pad, reproPadChunks)

	client := ws.NewBaseWsClient("ws://"+server.addr, ws.WithErrorFunc(func(error) {}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect() error = %v", err)
		}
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
	if strings.Contains(err.Error(), "aaaaaaaa") {
		t.Fatal("ConnectContext() error contains response header content")
	}
	if !strings.Contains(err.Error(), "handshake response header exceeds") {
		t.Fatalf("ConnectContext() error = %v, want handshake response header limit error", err)
	}
}

type headerSprayServer struct {
	addr  string
	ln    net.Listener
	mu    sync.Mutex
	conns []net.Conn
	wg    sync.WaitGroup
}

func newHeaderSprayServer(t *testing.T, prefix, pad []byte, repeats int) *headerSprayServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &headerSprayServer{addr: ln.Addr().String(), ln: ln}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, conn)
			s.mu.Unlock()
			s.wg.Add(1)
			go func(c net.Conn) {
				defer s.wg.Done()
				defer c.Close()
				if err := readUpgradeRequest(c); err != nil {
					return
				}
				if _, err := c.Write(prefix); err != nil {
					return
				}
				for range repeats {
					if _, err := c.Write(pad); err != nil {
						return
					}
				}
				_, _ = c.Write([]byte("\r\nContent-Length: 0\r\n\r\n"))
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		s.mu.Lock()
		for _, conn := range s.conns {
			_ = conn.Close()
		}
		s.mu.Unlock()
		s.wg.Wait()
	})
	return s
}

func readUpgradeRequest(c net.Conn) error {
	br := bufio.NewReader(c)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return err
		}
		if line == "\r\n" || line == "\n" {
			return nil
		}
	}
}
