package ws

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

var (
	globalTime   atomic.Int64
	globalCancel context.CancelFunc
	clockDone    chan struct{}
	clockMu      sync.Mutex
	clockRefs    int64

	// monoBase anchors the global clock to the monotonic timeline so that
	// heartbeat elapsed-time checks are immune to wall-clock adjustments.
	monoBase = time.Now()
)

// monoNowNanos returns nanoseconds elapsed since the process started. It is
// measured on the monotonic clock (time.Since uses the monotonic reading when
// both times carry one), so NTP or manual wall-clock changes never distort it.
func monoNowNanos() int64 {
	return time.Since(monoBase).Nanoseconds()
}

func StartGlobalClock() {
	// The reference count change and the ticker create/cancel decision must be
	// a single critical section: incrementing before locking (as it once did)
	// let a racing StopGlobalClock decrement back to zero and observe no live
	// clock, after which Start created the ticker despite having no references.
	clockMu.Lock()
	defer clockMu.Unlock()

	clockRefs++
	if clockRefs > 1 {
		return
	}

	if globalCancel != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	globalCancel = cancel
	globalTime.Store(monoNowNanos())
	done := make(chan struct{})
	clockDone = done

	go func() {
		defer close(done)
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				globalTime.Store(monoNowNanos())
			case <-ctx.Done():
				return
			}
		}
	}()
}

func StopGlobalClock() {
	clockMu.Lock()
	defer clockMu.Unlock()

	clockRefs = max(0, clockRefs-1)
	if clockRefs > 0 {
		return
	}

	if globalCancel != nil {
		globalCancel()
		// Join before releasing clockMu so a replacement cannot overlap the
		// previous worker's final clock read or publication.
		<-clockDone
		globalCancel = nil
	}
}

// GetNow returns the latest global clock reading in nanoseconds. The reading
// is anchored to the monotonic clock, so elapsed-time comparisons are not
// affected by wall-clock adjustments.
func GetNow() int64 {
	return globalTime.Load()
}
