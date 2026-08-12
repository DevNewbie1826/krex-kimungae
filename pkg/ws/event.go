package ws

import (
	"errors"

	"github.com/DevNewbie1826/krex/pkg/ws/bytebufferpool"
	"github.com/lxzan/gws"
)

type eventWrapper struct {
	c *BaseWsClient
}

func (w *eventWrapper) OnOpen(c *gws.Conn) {
	w.c.updateHeartbeat()
}

func (w *eventWrapper) OnClose(c *gws.Conn, err error) {
	// gws passes the stored read error (peer reset, protocol violation, EOF)
	// through OnClose. A peer close frame is delivered as *gws.CloseError —
	// including a normal code-1000 shutdown whose Error() is nonempty — so it
	// is not a read failure and must not be reported. Report only genuine
	// read-loop failures: a non-empty, non-close-frame error while the client
	// is not shutting down.
	var ce *gws.CloseError
	isCloseFrame := errors.As(err, &ce)
	if err != nil && !errors.Is(err, gws.ErrConnClosed) && !isCloseFrame && w.c.ctx.Err() == nil && err.Error() != "" {
		w.c.reportError(err)
	}
	w.c.transitionDisconnected(c)
}

func (w *eventWrapper) OnPing(c *gws.Conn, payload []byte) {
	w.c.updateHeartbeat()
	// RFC 6455 §5.5.3: a Pong answering a Ping must carry identical data.
	// enqueueSend copies non-empty payloads, so the queued Pong stays valid
	// after gws reuses its read buffer.
	if err := w.c.enqueueSend(gws.OpcodePong, payload); err != nil {
		w.c.reportError(err)
		if !errors.Is(err, ErrStopped) {
			w.c.transitionDisconnected(c)
		}
	}
}

func (w *eventWrapper) OnPong(c *gws.Conn, payload []byte) {
	w.c.updateHeartbeat()
}

func (w *eventWrapper) OnMessage(c *gws.Conn, msg *gws.Message) {
	defer msg.Close()
	w.c.updateHeartbeat()

	buf := bytebufferpool.Get()
	buf.Write(msg.Bytes())

	event := GetEvent()
	event.Buffer = buf
	w.c.dispatchEvent(event)
}
