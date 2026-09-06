package ws

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lxzan/gws"
)

func TestWriterWriteFailureReportsErrorCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wantErr := errors.New("write failed")
		errCh := make(chan error, 1)
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
			errCh <- err
		}))
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})

		client.stateMu.Lock()
		client.conn = new(gws.Conn)
		client.stateMu.Unlock()
		client.isConnected.Store(true)
		client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
			return wantErr
		}

		go client.runWriterLoop()

		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("hello")}

		select {
		case gotErr := <-errCh:
			if !errors.Is(gotErr, wantErr) {
				t.Fatalf("error callback = %v, want %v", gotErr, wantErr)
			}
		case <-time.After(200 * time.Millisecond):
			t.Fatal("error callback must be invoked on write failure")
		}
	})
}

func TestDisconnectedWriterDropsTextAndReportsError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errCh := make(chan error, 1)
		writeCh := make(chan queuedMessage, 1)
		client := NewBaseWsClient("ws://example.invalid", WithErrorFunc(func(err error) {
			errCh <- err
		}))
		t.Cleanup(func() {
			if err := client.Disconnect(); err != nil {
				t.Errorf("cleanup Disconnect() error = %v", err)
			}
		})
		client.writeMessageFunc = func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
			msg := queuedMessage{opcode: opcode}
			if len(payload) > 0 {
				msg.payload = append([]byte(nil), payload...)
			}
			writeCh <- msg
			return nil
		}

		go client.runWriterLoop()

		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("queued-text")}

		select {
		case gotErr := <-errCh:
			if !errors.Is(gotErr, ErrClosed) {
				t.Fatalf("error callback = %v, want %v", gotErr, ErrClosed)
			}
		case <-time.After(200 * time.Millisecond):
			t.Fatal("error callback must be invoked when disconnected writer drops text")
		}

		synctest.Wait()
		select {
		case <-writeCh:
			t.Fatal("disconnected writer must not write dropped text message")
		default:
		}

		client.stateMu.Lock()
		client.conn = new(gws.Conn)
		client.stateMu.Unlock()
		client.isConnected.Store(true)
		client.signalReconnect()

		synctest.Wait()
		select {
		case <-writeCh:
			t.Fatal("dropped text message must not be retried by library")
		default:
		}
	})
}

func TestOnPingEchoesPingPayload(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	w := &eventWrapper{c: client}
	const want = "ping-payload"
	payload := []byte(want)
	w.OnPing(nil, payload)

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodePong {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodePong)
	}
	if string(msg.payload) != want {
		t.Fatalf("pong payload = %q, want %q", msg.payload, want)
	}

	payload[0] = 'X'
	if string(msg.payload) != want {
		t.Fatal("pong payload must be a copy, not an alias of the ping payload")
	}
}
