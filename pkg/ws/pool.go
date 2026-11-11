package ws

import (
	"sync"
	"sync/atomic"

	"github.com/DevNewbie1826/krex/pkg/ws/bytebufferpool"
)

var eventPool = sync.Pool{
	New: func() any {
		return &WrappedEvent{}
	},
}

// WrappedEvent carries an event payload buffer; D-2: Buffer returns to the pool after the handler returns, so copy it to retain.
type WrappedEvent struct {
	Buffer    *bytebufferpool.ByteBuffer
	released  atomic.Bool
	onRelease func()
}

// Release returns the event and its buffer to the pool; D-8: never call Release inside a handler (double release can lose other messages).
func (e *WrappedEvent) Release() {
	if !e.released.CompareAndSwap(false, true) {
		return
	}

	if e.Buffer != nil {
		bytebufferpool.Put(e.Buffer)
		e.Buffer = nil
	}

	if e.onRelease != nil {
		e.onRelease()
		e.onRelease = nil
	}

	eventPool.Put(e)
}

func GetEvent() *WrappedEvent {
	event := eventPool.Get().(*WrappedEvent)
	event.Buffer = nil
	event.onRelease = nil
	event.released.Store(false)
	return event
}
