package ws

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lxzan/gws"
)

type sendQueueFrame struct {
	conn    *gws.Conn
	opcode  gws.Opcode
	payload string
}

type sendQueuePeer struct {
	gws.BuiltinEventHandler
	frames chan sendQueueFrame
}

func (p *sendQueuePeer) OnMessage(conn *gws.Conn, msg *gws.Message) {
	defer msg.Close()
	p.frames <- sendQueueFrame{conn: conn, opcode: msg.Opcode, payload: string(msg.Bytes())}
}

func (p *sendQueuePeer) OnPing(conn *gws.Conn, payload []byte) {
	p.frames <- sendQueueFrame{conn: conn, opcode: gws.OpcodePing, payload: string(payload)}
}

func (p *sendQueuePeer) OnPong(conn *gws.Conn, payload []byte) {
	p.frames <- sendQueueFrame{conn: conn, opcode: gws.OpcodePong, payload: string(payload)}
}

func TestSendQueueDropsOldConnectionFramesBeforeReplay(t *testing.T) {
	// Given: one real connection with a writer paused before its socket write.
	const subscriptionCount = 257 // Replay must also work beyond queue capacity.
	peer := &sendQueuePeer{frames: make(chan sendQueueFrame, subscriptionCount+8)}
	upgrader := gws.NewUpgrader(peer, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	drops := make(chan error, 8)
	client := NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		WithPingInterval(3600), WithPingTimeout(7200), WithErrorFunc(func(err error) {
			if errors.Is(err, ErrClosed) {
				drops <- err
			}
		}))
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	stalled := make(chan struct{})
	resume := make(chan struct{})
	client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
		if string(payload) == "stall" {
			close(stalled)
			select {
			case <-resume:
			case <-client.ctx.Done():
				return ErrStopped
			}
		}
		return conn.WriteMessage(opcode, payload)
	}
	receive := func() sendQueueFrame {
		t.Helper()
		select {
		case frame := <-peer.frames:
			return frame
		case <-time.After(3 * time.Second):
			t.Fatal("server did not receive a frame")
			return sendQueueFrame{}
		}
	}

	if err := client.ConnectContext(t.Context()); err != nil {
		t.Fatalf("ConnectContext() error = %v", err)
	}
	var initial sendQueueFrame
	for i := range subscriptionCount {
		subscription := fmt.Sprintf("SUB-%03d", i)
		if err := client.Subscribe([]byte(subscription)); err != nil {
			t.Fatalf("Subscribe() error = %v", err)
		}
		initial = receive()
		if initial.opcode != gws.OpcodeText || initial.payload != subscription {
			t.Fatalf("initial frame = %+v, want text %q", initial, subscription)
		}
	}
	if err := client.Send([]byte("stall")); err != nil {
		t.Fatalf("Send(stall) error = %v", err)
	}
	select {
	case <-stalled:
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not reach the stall")
	}
	for _, opcode := range []gws.Opcode{gws.OpcodeText, gws.OpcodeBinary, gws.OpcodePing, gws.OpcodePong} {
		if err := client.enqueueSend(opcode, []byte("stale")); err != nil {
			t.Fatalf("enqueueSend(%v) error = %v", opcode, err)
		}
	}

	// When: reconnect while those frames are still queued behind the old write.
	client.transitionDisconnected(client.currentConn())
	if err := client.ConnectContext(t.Context()); err != nil {
		t.Fatalf("reconnect error = %v", err)
	}
	if err := client.Send([]byte("fresh")); err != nil {
		t.Fatalf("Send(fresh) error = %v", err)
	}
	close(resume)

	// Then: replay is first; a fresh send fences every old queued frame.
	replay := receive()
	if replay.conn == initial.conn || replay.opcode != gws.OpcodeText || replay.payload != "SUB-000" {
		t.Fatalf("first replacement frame = %+v, want text replay SUB-000 on a new connection", replay)
	}
	for i := 1; i < subscriptionCount; i++ {
		frame := receive()
		want := fmt.Sprintf("SUB-%03d", i)
		if frame.conn != replay.conn || frame.opcode != gws.OpcodeText || frame.payload != want {
			t.Fatalf("replacement frame %d = %+v, want text replay %q", i, frame, want)
		}
	}
	fresh := receive()
	if fresh.conn != replay.conn || fresh.opcode != gws.OpcodeText || fresh.payload != "fresh" {
		t.Fatalf("frame after replay = %+v, want fresh text on the replacement connection", fresh)
	}
	for range 2 {
		select {
		case <-drops:
		case <-time.After(3 * time.Second):
			t.Fatal("stale data frame did not report ErrClosed")
		}
	}
	select {
	case err := <-drops:
		t.Fatalf("extra drop error = %v; stale control frames must drop silently", err)
	default:
	}
	t.Log("replacement received every replay then fresh; four stale frame types dropped, data drops reported ErrClosed")
}
