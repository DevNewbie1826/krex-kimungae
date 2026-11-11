package ws

import (
	"bytes"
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

func TestMonitorReconnectsAndReplaysWhenCustomPingStalls(t *testing.T) {
	// Given a peer that stops reading after its initial subscription.
	type receipt struct {
		connection int32
		payload    string
	}
	received := make(chan receipt, 4)
	release := make(chan struct{})
	var connections atomic.Int32
	var peers sync.WaitGroup
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peers.Add(1)
		defer peers.Done()
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close peer: %v", err)
			}
		}()
		n := connections.Add(1)
		if err := socket.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
			t.Errorf("peer read deadline: %v", err)
			return
		}
		msg, err := socket.ReadMessage()
		if err != nil {
			t.Errorf("read subscription on connection %d: %v", n, err)
			return
		}
		got := receipt{connection: n, payload: string(msg.Bytes())}
		if err := msg.Close(); err != nil {
			t.Errorf("release message: %v", err)
			return
		}
		received <- got
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
		peers.Wait()
	})

	pingEntered := make(chan struct{})
	pingReturned := make(chan struct{})
	var firstPing sync.Once
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(1), WithPingTimeout(2),
		WithErrorFunc(func(error) {}),
		WithPingFunc(func(conn *gws.Conn) error {
			firstPing.Do(func() { close(pingEntered) })
			err := conn.WriteMessage(gws.OpcodeText, []byte("PING"))
			select {
			case <-pingReturned:
			default:
				close(pingReturned)
			}
			return err
		}))
	client.backoffBase = 25 * time.Millisecond
	client.backoffMax = client.backoffBase
	client.backoffJitter = 0
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	first := client.currentConn()
	t.Cleanup(func() {
		// Unfixed bases also need bounded cleanup of the blocked write.
		if err := first.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("close initial transport: %v", err)
		}
		if err := client.Disconnect(); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	const subscription = "SUB heartbeat-backstop"
	if err := client.Subscribe([]byte(subscription)); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-received:
		if got != (receipt{connection: 1, payload: subscription}) {
			t.Fatalf("initial subscription = %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("initial subscription did not arrive")
	}

	// When a frame larger than the socket buffers holds the gws write lock,
	// the custom ping must also wait for that lock on the heartbeat goroutine.
	start := time.Now()
	if err := client.Send(bytes.Repeat([]byte("x"), 16<<20)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pingEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("custom ping did not start")
	}

	// Then a replacement connection receives the original subscription.
	select {
	case got := <-received:
		if got != (receipt{connection: 2, payload: subscription}) {
			t.Fatalf("replayed subscription = %+v", got)
		}
		t.Logf("reconnect and replay arrived after %v", time.Since(start))
	case <-time.After(7 * time.Second):
		select {
		case <-pingReturned:
			t.Errorf("custom ping returned without recovery")
		default:
			t.Log("custom ping is still blocked")
		}
		t.Fatalf("no reconnect and replay: connections=%d", connections.Load())
	}
}

type heartbeatTimeoutPeer struct {
	gws.BuiltinEventHandler
	closed chan time.Time
}

func (h *heartbeatTimeoutPeer) OnPing(*gws.Conn, []byte) {}

func (h *heartbeatTimeoutPeer) OnClose(*gws.Conn, error) {
	select {
	case h.closed <- time.Now():
	default:
	}
}

func TestMonitorBackstopPreservesNormalPingTimeout(t *testing.T) {
	// Given a peer that reads control writes but never answers pings.
	closed := make(chan time.Time, 1)
	var peers sync.WaitGroup
	upgrader := gws.NewUpgrader(&heartbeatTimeoutPeer{closed: closed}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peers.Add(1)
		defer peers.Done()
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		socket.ReadLoop()
	}))
	t.Cleanup(func() {
		server.Close()
		peers.Wait()
	})
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(2), WithPingTimeout(3), WithErrorFunc(func(error) {}))
	client.backoffBase = 25 * time.Millisecond
	client.backoffMax = client.backoffBase
	client.backoffJitter = 0
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("disconnect: %v", err)
		}
	})
	start := time.Now()

	// Then the normal second tick disconnects at four seconds, before the
	// backstop's five-second threshold, without an early monitor disconnect.
	select {
	case at := <-closed:
		elapsed := at.Sub(start)
		if elapsed < 3500*time.Millisecond || elapsed >= 5*time.Second {
			t.Fatalf("normal heartbeat disconnected after %v, want second ping tick before backstop", elapsed)
		}
		t.Logf("normal heartbeat disconnected after %v", elapsed)
	case <-time.After(6 * time.Second):
		t.Fatal("normal heartbeat did not disconnect before backstop")
	}
}
