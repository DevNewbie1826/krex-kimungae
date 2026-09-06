package ws

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

// A worker callback would miss the regression: this callback runs on the gws
// read-loop stack, so joining that loop from Disconnect would self-deadlock.
func TestDisconnectFromReadLoopCallbackDoesNotSelfDeadlock(t *testing.T) {
	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	serverDone := make(chan struct{})
	sendMalformed := make(chan struct{}, 1)
	defer close(sendMalformed)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(serverDone)
		socket, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() {
			if err := socket.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close server connection: %v", err)
			}
		}()
		<-sendMalformed
		// FIN=1, RSV1=1, text, empty payload without negotiated compression.
		// This forces OnClose on the client's read-loop stack, not its workers.
		if _, err := socket.NetConn().Write([]byte{0xC1, 0x00}); err != nil {
			t.Errorf("write malformed frame: %v", err)
			return
		}
		socket.ReadLoop()
	}))
	t.Cleanup(server.Close)

	disconnectDone := make(chan error, 1)
	callbackFired := make(chan error, 1)
	var callbackOnce sync.Once
	var client *BaseWsClient
	client = NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"), WithErrorFunc(func(err error) {
		callbackOnce.Do(func() {
			callbackFired <- err
			disconnectDone <- client.Disconnect()
		})
	}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	// This fixture owns one connection. A missing error callback must fail
	// without letting the monitor reconnect to a second protocol violator.
	client.reconnectEnabled.Store(false)
	sendMalformed <- struct{}{}
	select {
	case err := <-callbackFired:
		if err == nil {
			t.Fatal("malformed frame must report a read-loop error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read-loop error callback never fired")
	}
	select {
	case err := <-disconnectDone:
		if err != nil {
			t.Fatalf("Disconnect() from read-loop callback error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Disconnect() from a read-loop callback self-deadlocked")
	}
	select {
	case <-serverDone:
	case <-time.After(3 * time.Second):
		t.Fatal("server read loop did not exit after client Disconnect")
	}
}
