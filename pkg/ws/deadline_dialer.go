package ws

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxzan/gws"
)

// Matches the default net.Dialer timeout gws installs when ClientOption has no
// NewDialer.
const defaultGwsDialTimeout = 5 * time.Second

func contextDeadline(ctx context.Context) (time.Time, bool) {
	if ctx == nil {
		return time.Time{}, false
	}

	return ctx.Deadline()
}

func applyDeadlineBoundOption(option *gws.ClientOption, deadline time.Time, ctx context.Context, watcher *connectCancelWatcher) *deadlineConnState {
	if option == nil {
		return nil
	}

	remaining := time.Until(deadline)
	if remaining <= 0 {
		return nil
	}

	if option.HandshakeTimeout <= 0 || option.HandshakeTimeout > remaining {
		option.HandshakeTimeout = remaining
	}

	state := &deadlineConnState{}
	state.active.Store(true)
	baseNewDialer := option.NewDialer
	resolveDialer := func() (gws.Dialer, error) {
		if baseNewDialer == nil {
			return &net.Dialer{Timeout: remaining}, nil
		}

		dialer, err := baseNewDialer()
		if err != nil {
			return nil, err
		}
		if dialer == nil {
			return &net.Dialer{Timeout: remaining}, nil
		}

		if nd, ok := dialer.(*net.Dialer); ok {
			clone := *nd
			if clone.Timeout <= 0 || clone.Timeout > remaining {
				clone.Timeout = remaining
			}
			return &clone, nil
		}

		return dialer, nil
	}

	option.NewDialer = func() (gws.Dialer, error) {
		base, err := resolveDialer()
		if err != nil {
			return nil, err
		}
		return &deadlineBoundDialer{
			base:     base,
			timeout:  remaining,
			deadline: deadline,
			option:   option,
			state:    state,
			ctx:      ctx,
			watcher:  watcher,
		}, nil
	}

	return state
}

type deadlineBoundDialer struct {
	base     gws.Dialer
	timeout  time.Duration
	deadline time.Time
	option   *gws.ClientOption
	state    *deadlineConnState
	ctx      context.Context
	watcher  *connectCancelWatcher
}

func (d *deadlineBoundDialer) Dial(network, addr string) (net.Conn, error) {
	if d.ctx != nil {
		if err := d.ctx.Err(); err != nil {
			return nil, err
		}
	}

	deadline := d.deadline
	if deadline.IsZero() {
		if d.timeout <= 0 {
			return nil, context.DeadlineExceeded
		}
		deadline = time.Now().Add(d.timeout)
	} else if !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}

	base := d.base
	if base == nil {
		base = &net.Dialer{Timeout: time.Until(deadline)}
	}

	// Prefer the context-aware path: DialContext is cancellable, so a dial
	// that blocks past the deadline cannot strand a goroutine that never
	// returns. *net.Dialer satisfies this interface; the absolute deadline
	// (the earlier of the dialer's own timeout and this deadline) governs,
	// and its KeepAlive setting is preserved.
	dc, ok := base.(contextDialer)
	if !ok {
		// A legacy Dial-only dialer cannot be canceled: spawning a goroutine
		// and abandoning it on timeout would leak it forever if the dial never
		// returns, so fail loudly instead of leaking.
		return nil, fmt.Errorf("deadline-bound WebSocket connect requires a context-aware dialer implementing DialContext")
	}

	// Derive the dial context from the caller's context so an earlier caller
	// cancellation propagates into DialContext while the absolute deadline
	// still bounds the dial.
	parent := d.ctx
	if parent == nil {
		parent = context.Background()
	}
	dialCtx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	conn, err := dc.DialContext(dialCtx, network, addr)
	if err != nil {
		if ctxErr := connectContextError(d.ctx, deadline, true); ctxErr != nil {
			return nil, ctxErr
		}
		if dialErr := dialCtx.Err(); dialErr != nil {
			return nil, dialErr
		}
		return nil, err
	}
	return d.afterDial(conn, deadline)
}

func (d *deadlineBoundDialer) afterDial(conn net.Conn, deadline time.Time) (net.Conn, error) {
	if conn == nil {
		return nil, nil
	}

	if err := connectContextError(d.ctx, deadline, true); err != nil {
		_ = conn.Close()
		return nil, err
	}

	remaining := time.Until(deadline)
	if remaining <= 0 {
		_ = conn.Close()
		if err := connectContextError(d.ctx, deadline, true); err != nil {
			return nil, err
		}
		return nil, context.DeadlineExceeded
	}

	// The dial has consumed part of the absolute deadline budget. Re-clamp the
	// handshake timeout to what is left so gws does not start a second full
	// timeout window for TLS and the WebSocket upgrade.
	if d.option != nil && (d.option.HandshakeTimeout <= 0 || d.option.HandshakeTimeout > remaining) {
		d.option.HandshakeTimeout = remaining
	}

	var out net.Conn = conn
	if d.state != nil {
		out = &deadlineCappedConn{Conn: conn, deadline: deadline, state: d.state}
	}
	if d.watcher != nil {
		out = d.watcher.watchConn(out)
	}
	if err := connectContextError(d.ctx, deadline, true); err != nil {
		_ = out.Close()
		return nil, err
	}
	return out, nil
}

type deadlineConnState struct {
	active atomic.Bool
}

func (s *deadlineConnState) disable() {
	if s == nil {
		return
	}
	s.active.Store(false)
}

// deadlineCappedConn keeps connection deadlines during connect from extending
// past the absolute connect deadline. gws clears the handshake deadline on
// success; once the connect attempt returns, the cap is disabled so later
// connection deadlines are unaffected.
type deadlineCappedConn struct {
	net.Conn
	deadline time.Time
	state    *deadlineConnState
}

func (c *deadlineCappedConn) capDeadline(t time.Time) time.Time {
	if c.state == nil || !c.state.active.Load() || t.IsZero() || !c.deadline.Before(t) {
		return t
	}
	return c.deadline
}

func (c *deadlineCappedConn) SetDeadline(t time.Time) error {
	return c.Conn.SetDeadline(c.capDeadline(t))
}

func (c *deadlineCappedConn) SetReadDeadline(t time.Time) error {
	return c.Conn.SetReadDeadline(c.capDeadline(t))
}

func (c *deadlineCappedConn) SetWriteDeadline(t time.Time) error {
	return c.Conn.SetWriteDeadline(c.capDeadline(t))
}

// connectContextError reports the context outcome with precedence: an
// explicit context error (notably context.Canceled from an early caller
// cancel) wins over deadline expiry, which wins over the underlying
// dial/handshake error. A deadline-bearing context canceled before its
// deadline therefore still returns context.Canceled even if the deadline also
// elapsed while the failure was unwinding.
func connectContextError(ctx context.Context, deadline time.Time, hasDeadline bool) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if hasDeadline && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

// applyCancelableOption makes a deadline-less cancelable context abort the
// dial and the WebSocket handshake. Deadline-bearing contexts are wrapped by
// applyDeadlineBoundOption, which applies the absolute deadline budget and
// shares the same cancellation watcher so early cancellation is still honored.
func applyCancelableOption(option *gws.ClientOption, ctx context.Context, watcher *connectCancelWatcher) {
	if option == nil || ctx == nil || watcher == nil {
		return
	}

	baseNewDialer := option.NewDialer
	option.NewDialer = func() (gws.Dialer, error) {
		var base gws.Dialer
		if baseNewDialer != nil {
			dialer, err := baseNewDialer()
			if err != nil {
				return nil, err
			}
			base = dialer
		}
		if base == nil {
			base = &net.Dialer{Timeout: defaultGwsDialTimeout}
		}
		return &cancelableDialer{base: base, ctx: ctx, watcher: watcher}, nil
	}
}

type contextDialer interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}

type cancelableDialer struct {
	base    gws.Dialer
	ctx     context.Context
	watcher *connectCancelWatcher
}

func (d *cancelableDialer) Dial(network, addr string) (net.Conn, error) {
	if err := d.ctx.Err(); err != nil {
		return nil, err
	}

	var (
		conn net.Conn
		err  error
	)
	if cd, ok := d.base.(contextDialer); ok {
		conn, err = cd.DialContext(d.ctx, network, addr)
	} else {
		// A legacy Dial-only dialer cannot observe cancellation. Call it
		// directly rather than spawning a goroutine that could outlive the
		// canceled connect attempt forever; cancellation is checked on return.
		conn, err = d.base.Dial(network, addr)
	}
	if err != nil {
		if ctxErr := d.ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	if ctxErr := d.ctx.Err(); ctxErr != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return nil, ctxErr
	}
	conn = d.watcher.watchConn(conn)
	if ctxErr := d.ctx.Err(); ctxErr != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return nil, ctxErr
	}
	return conn, nil
}

// connectCancelWatcher closes the dialed connection when a cancelable context
// is canceled during the WebSocket handshake. Both deadline-bearing and
// deadline-less contexts use it; the watcher is always stopped and joined
// before the connect attempt returns, so a successful connection is not
// closed by a later context cancellation.
type connectCancelWatcher struct {
	mu       sync.Mutex
	conn     net.Conn
	canceled bool
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

func newConnectCancelWatcher(ctx context.Context) *connectCancelWatcher {
	w := &connectCancelWatcher{
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	go func() {
		defer close(w.done)
		select {
		case <-ctx.Done():
			w.mu.Lock()
			w.canceled = true
			conn := w.conn
			w.mu.Unlock()
			if conn != nil {
				_ = conn.Close()
			}
		case <-w.stop:
		}
	}()
	return w
}

func (w *connectCancelWatcher) watchConn(conn net.Conn) net.Conn {
	if conn == nil {
		return nil
	}
	w.mu.Lock()
	w.conn = conn
	canceled := w.canceled
	w.mu.Unlock()
	if canceled {
		_ = conn.Close()
	}
	return conn
}

func (w *connectCancelWatcher) stopWatching() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() { close(w.stop) })
	<-w.done
}
