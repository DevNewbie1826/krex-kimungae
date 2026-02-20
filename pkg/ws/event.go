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
	w.c.transitionDisconnected(c)
}

func (w *eventWrapper) OnPing(c *gws.Conn, payload []byte) {
	w.c.updateHeartbeat()
	if err := w.c.enqueueSend(gws.OpcodePong, nil); err != nil {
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
