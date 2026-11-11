package ws

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

func TestConnectRefreshesHeartbeatBeforePublishingConnection(t *testing.T) {
	previousProcs := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(previousProcs) })

	upgrader := gws.NewUpgrader(&gws.BuiltinEventHandler{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() {
			if err := conn.NetConn().Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close server connection: %v", err)
			}
		}()
		conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	// There is no hook between the connected store and the heartbeat refresh.
	// Sample that window from another processor across real socket handshakes.
	for attempt := range 256 {
		if !t.Run(strconv.Itoa(attempt), func(t *testing.T) {
			client := NewBaseWsClient("ws" + strings.TrimPrefix(server.URL, "http"))
			t.Cleanup(func() {
				if err := client.Disconnect(); err != nil {
					t.Errorf("Disconnect: %v", err)
				}
			})
			const staleHeartbeat = 1
			client.lastHeartbeat.Store(staleHeartbeat)
			ready := make(chan struct{})
			observed := make(chan int64, 1)
			go func() {
				close(ready)
				for !client.isConnected.Load() {
					select {
					case <-client.ctx.Done():
						return
					default:
					}
				}
				observed <- client.lastHeartbeat.Load()
			}()
			<-ready

			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			if err := client.ConnectContext(ctx); err != nil {
				t.Fatalf("ConnectContext: %v", err)
			}
			select {
			case heartbeat := <-observed:
				if heartbeat <= staleHeartbeat {
					t.Fatalf("connected state exposed stale heartbeat %d", heartbeat)
				}
			case <-ctx.Done():
				t.Fatal("connected state was not observed")
			}
		}) {
			return
		}
	}
}
