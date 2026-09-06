package ws

import (
	"context"
	"errors"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

// DialContext exits only when the actual deadline-bound context is cancelled.
type ctxBlockingDialer struct {
	exited chan struct{}
}

func (ctxBlockingDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("ctxBlockingDialer.Dial must not be called")
}

func (d ctxBlockingDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	defer close(d.exited)
	<-ctx.Done()
	return nil, ctx.Err()
}

// Keep a mistaken legacy dial blocked until cleanup, so regressions fail
// without permanently stranding the fixture goroutine.
type dialOnlyDialer struct {
	started chan struct{}
	release chan struct{}
}

func (d dialOnlyDialer) Dial(network, addr string) (net.Conn, error) {
	close(d.started)
	<-d.release
	return nil, errors.New("dialOnlyDialer.Dial must not be called")
}

func TestDeadlineBoundDialContextTimeoutDoesNotLeakGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exited := make(chan struct{})
		d := &deadlineBoundDialer{base: ctxBlockingDialer{exited: exited}, timeout: 20 * time.Millisecond}
		done := make(chan error, 1)
		go func() {
			conn, err := d.Dial("tcp", "127.0.0.1:1")
			if conn != nil {
				t.Error("deadline-bound dial returned a non-nil conn on timeout")
			}
			done <- err
		}()
		select {
		case err := <-done:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Dial() error = %v, want DeadlineExceeded", err)
			}
		case <-time.After(time.Second):
			t.Fatal("deadline-bound dial never returned after timeout")
		}
		synctest.Wait()
		select {
		case <-exited:
		default:
			t.Fatal("DialContext must exit, not leave an abandoned dial goroutine")
		}
	})
}

func TestDeadlineBoundDialRejectsDialOnlyBeforeCalling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		d := &deadlineBoundDialer{
			base:    dialOnlyDialer{started: started, release: release},
			timeout: 50 * time.Millisecond,
		}
		done := make(chan error, 1)
		go func() {
			conn, err := d.Dial("tcp", "127.0.0.1:1")
			if conn != nil {
				t.Error("rejection returned a non-nil conn")
			}
			done <- err
		}()
		select {
		case err := <-done:
			const wantErr = "deadline-bound WebSocket connect requires a context-aware dialer implementing DialContext"
			if err == nil || err.Error() != wantErr {
				t.Fatalf("Dial() error = %v, want %q", err, wantErr)
			}
		case <-started:
			t.Fatal("dialOnlyDialer.Dial was invoked before rejection")
		case <-time.After(time.Second):
			t.Fatal("deadline-bound dial never returned")
		}
		// Even an asynchronously spawned Dial must have run to its blocking
		// receive before quiescence; no scheduler-dependent absence window.
		synctest.Wait()
		select {
		case <-started:
			t.Fatal("dialOnlyDialer.Dial was invoked after rejection")
		default:
		}
	})
}
