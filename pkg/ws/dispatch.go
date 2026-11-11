package ws

import (
	"fmt"
	"log"

	"github.com/panjf2000/ants/v2"
)

// D-1: Handlers run in parallel on an ants pool (default 16); message order is not guaranteed.
// D-7: Handler may still be called after Disconnect returns for events already queued (up to 8192).
func (c *BaseWsClient) enqueueEvent(event *WrappedEvent) (ok bool, err error) {
	if event == nil {
		return false, nil
	}

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("ws enqueue event panic: %v", r)
			ok = false
		}
	}()

	// The mutex serializes sends against closeEventQueue: once the queue is
	// closed, producers observe eventClosed and return ErrStopped instead of
	// panicking on a send to a closed channel.
	c.eventMu.Lock()
	defer c.eventMu.Unlock()

	if c.eventClosed {
		return false, ErrStopped
	}

	select {
	case <-c.ctx.Done():
		return false, ErrStopped
	case c.eventQueue <- event:
		return true, nil
	default:
		return false, ErrEventQueueFull
	}
}

func (c *BaseWsClient) dispatchEvent(event *WrappedEvent) {
	if event == nil {
		return
	}

	ok, err := c.enqueueEvent(event)
	if !ok {
		if err != nil {
			c.reportError(err)
		}
		event.Release()
	}
}

func (c *BaseWsClient) closeEventQueue() {
	c.eventQueueCloseOnce.Do(func() {
		c.eventMu.Lock()
		c.eventClosed = true
		close(c.eventQueue)
		c.eventMu.Unlock()
	})
}

func (c *BaseWsClient) reportError(err error) {
	if err == nil {
		return
	}

	if c.errorFunc != nil {
		c.errorFunc(err)
		return
	}

	log.Println("WS error:", err)
}

func (c *BaseWsClient) runEventLoop() {
	pool, err := ants.NewPoolWithFunc(c.workerNum, c.handleEvent)
	if err != nil {
		c.reportError(err)
		c.runEventLoopInline()
		return
	}
	defer pool.Release()

	for event := range c.eventQueue {
		if err := pool.Invoke(event); err != nil {
			c.reportError(err)
			event.Release()
		}
	}
}

func (c *BaseWsClient) runEventLoopInline() {
	for event := range c.eventQueue {
		c.handleEvent(event)
	}
}

func (c *BaseWsClient) handleEvent(i any) {
	ev, ok := i.(*WrappedEvent)
	if !ok || ev == nil {
		return
	}

	defer ev.Release()
	defer func() {
		if r := recover(); r != nil {
			c.reportError(fmt.Errorf("ws handler panic: %v", r))
		}
	}()

	if c.handlerFunc != nil {
		c.handlerFunc(ev)
	}
}
