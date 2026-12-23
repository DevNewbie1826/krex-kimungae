package ws_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

// A deadline-less cancelable context must abort an in-progress WebSocket
// upgrade handshake instead of waiting for the gws 5s handshake timeout.
func TestConnectContextCancelableHandshakeAbortsOnCancel(t *testing.T) {
	requestSeen := make(chan struct{})
	release := make(chan struct{})
	var seenOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenOnce.Do(func() { close(requestSeen) })
		<-release
	}))

	client := ws.NewBaseWsClient("ws" + strings.TrimPrefix(server.URL, "http"))
	ctx, cancel := context.WithCancel(context.Background())
	connectDone := make(chan struct{})
	errCh := make(chan error, 1)
	t.Cleanup(func() {
		cancel()
		close(release)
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
			t.Fatalf("ConnectContext() error = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(canceledAt); elapsed > time.Second {
			t.Fatalf("ConnectContext took %v to return after cancel; want <= 1s", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatalf("ConnectContext still blocked %v after cancel (no deadline); gws handshake timeout is 5s", time.Since(canceledAt))
	}
}
