package ws

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/lxzan/gws"
)

func contextDeadline(ctx context.Context) (time.Time, bool) {
	if ctx == nil {
		return time.Time{}, false
	}

	return ctx.Deadline()
}

func applyDeadlineBoundOption(option *gws.ClientOption, remaining time.Duration) {
	if option == nil {
		return
	}

	if option.HandshakeTimeout <= 0 || option.HandshakeTimeout > remaining {
		option.HandshakeTimeout = remaining
	}

	baseNewDialer := option.NewDialer
	if baseNewDialer == nil {
		option.NewDialer = func() (gws.Dialer, error) {
			return &net.Dialer{Timeout: remaining}, nil
		}
		return
	}

	option.NewDialer = func() (gws.Dialer, error) {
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

		return &deadlineBoundDialer{base: dialer, timeout: remaining}, nil
	}
}

type deadlineBoundDialer struct {
	base    gws.Dialer
	timeout time.Duration
}

func (d *deadlineBoundDialer) Dial(network, addr string) (net.Conn, error) {
	if d.timeout <= 0 {
		return nil, context.DeadlineExceeded
	}

	if d.base == nil {
		nd := net.Dialer{Timeout: d.timeout}
		return nd.DialContext(context.Background(), network, addr)
	}

	// Prefer the context-aware path: DialContext is cancellable, so a dial
	// that blocks past the deadline cannot strand a goroutine that never
	// returns. *net.Dialer satisfies this interface; the context deadline
	// (the earlier of d.timeout and the dialer's own Timeout) governs, and
	// its KeepAlive setting is preserved.
	if dc, ok := d.base.(interface {
		DialContext(ctx context.Context, network, addr string) (net.Conn, error)
	}); ok {
		ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
		defer cancel()
		return dc.DialContext(ctx, network, addr)
	}

	// A legacy Dial-only dialer cannot be canceled: spawning a goroutine and
	// abandoning it on timeout would leak it forever if the dial never
	// returns, so fail loudly instead of leaking.
	return nil, fmt.Errorf("deadline-bound WebSocket connect requires a context-aware dialer implementing DialContext")
}
