package ws

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func TestSynctestReconnectBackoffSchedule(t *testing.T) {
	for _, tc := range []struct {
		name   string
		random float64
		delays []time.Duration
	}{
		{"lower_jitter", 0, []time.Duration{5, 8, 12, 12}},
		{"midpoint", 0.5, []time.Duration{5, 10, 15, 15}},
		{"upper_jitter", 1, []time.Duration{6, 12, 15, 15}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := NewBaseWsClient("ws://synctest.invalid")
				t.Cleanup(func() {
					if err := client.Disconnect(); err != nil {
						t.Errorf("Disconnect: %v", err)
					}
				})
				client.randFloat64 = func() float64 { return tc.random }
				attempts := make(chan time.Time, 8)
				dialErr := errors.New("upstream unavailable")
				client.newClientFunc = func(gws.Event, *gws.ClientOption) (*gws.Conn, *http.Response, error) {
					attempts <- time.Now()
					return nil, nil, dialErr
				}

				if err := client.Connect(); !errors.Is(err, dialErr) {
					t.Fatalf("Connect: %v, want %v", err, dialErr)
				}
				initial := receiveSynctest(t, attempts)
				previous := receiveSynctest(t, attempts)
				if delay := previous.Sub(initial); delay != 0 {
					t.Fatalf("first monitor retry delayed by %v, want immediate", delay)
				}
				for attempt, seconds := range tc.delays {
					next := receiveSynctest(t, attempts)
					if got, want := next.Sub(previous), seconds*time.Second; got != want {
						t.Fatalf("retry %d delay = %v, want %v", attempt, got, want)
					}
					previous = next
				}
			})
		})
	}
}

func TestSynctestHeartbeatTimeoutReconnects(t *testing.T) {
	// The process anchor predates the bubble's fake year-2000 clock.
	// Restore it only after Test has joined every goroutine using it.
	savedBase := monoBase
	defer func() { monoBase = savedBase }()
	synctest.Test(t, func(t *testing.T) {
		monoBase = time.Now().Add(-time.Second)
		client, peers := newSynctestPipeClient(t, WithPingInterval(2), WithPingTimeout(5))
		if err := client.Connect(); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		first := receiveSynctest(t, peers)
		synctest.Wait()

		// Advance fake time to the expiry boundary, not a scheduling sleep.
		<-time.After(5 * time.Second)
		synctest.Wait()
		select {
		case <-peers:
			t.Fatal("reconnected before heartbeat timeout")
		default:
		}
		second := receiveSynctest(t, peers)
		if elapsed := second.opened.Sub(first.opened); elapsed != 6*time.Second {
			t.Fatalf("heartbeat reconnect at %v, want first ping tick after 5s: 6s", elapsed)
		}
	})
}

func TestSynctestSubscriptionsReplayAfterReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, peers := newSynctestPipeClient(t, WithPingInterval(120))
		if err := client.Connect(); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		first := receiveSynctest(t, peers)
		subscriptions := []string{`{"type":"ticker","codes":["KRW-BTC"]}`, `{"type":"trade","codes":["KRW-ETH"]}`}
		for _, payload := range subscriptions {
			if err := client.Subscribe([]byte(payload)); err != nil {
				t.Fatalf("Subscribe: %v", err)
			}
			if got := receiveSynctest(t, first.messages); got != payload {
				t.Fatalf("initial subscription = %q, want %q", got, payload)
			}
		}
		synctest.Wait()

		if err := first.conn.WriteClose(1000, nil); err != nil {
			t.Fatalf("peer close: %v", err)
		}
		second := receiveSynctest(t, peers)
		for _, want := range subscriptions {
			if got := receiveSynctest(t, second.messages); got != want {
				t.Fatalf("replayed subscription = %q, want %q", got, want)
			}
		}
		synctest.Wait()
		select {
		case extra := <-second.messages:
			t.Fatalf("unexpected extra replay: %q", extra)
		default:
		}
	})
}

type synctestPeer struct {
	gws.BuiltinEventHandler
	conn     *gws.Conn
	opened   time.Time
	messages chan string
}

// Consume pings without answering, so only the client's timeout can reconnect.
func (*synctestPeer) OnPing(*gws.Conn, []byte) {}

func (p *synctestPeer) OnMessage(_ *gws.Conn, msg *gws.Message) {
	defer msg.Close()
	p.messages <- string(msg.Bytes())
}

func newSynctestPipeClient(t *testing.T, options ...Option) (*BaseWsClient, <-chan *synctestPeer) {
	t.Helper()
	client := NewBaseWsClient("ws://synctest.invalid", options...)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("Disconnect: %v", err)
		}
		synctest.Wait()
	})
	peers := make(chan *synctestPeer, 8)
	client.newClientFunc = func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
		serverSide, clientSide := net.Pipe()
		go func() {
			defer func() {
				if err := serverSide.Close(); err != nil {
					t.Errorf("close peer pipe: %v", err)
				}
			}()
			reader := bufio.NewReader(serverSide)
			request, err := http.ReadRequest(reader)
			if err != nil {
				t.Errorf("read handshake: %v", err)
				return
			}
			peer := &synctestPeer{opened: time.Now(), messages: make(chan string, 8)}
			upgrader := gws.NewUpgrader(peer, nil)
			peer.conn, err = upgrader.UpgradeFromConn(serverSide, reader, request)
			if err != nil {
				t.Errorf("upgrade peer: %v", err)
				return
			}
			peers <- peer
			peer.conn.ReadLoop()
		}()
		return gws.NewClientFromConn(handler, option, clientSide)
	}
	return client, peers
}

func receiveSynctest[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(time.Minute):
		t.Fatal("expected websocket event within one minute of fake time")
		var zero T
		return zero
	}
}
