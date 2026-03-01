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
	clockMu      sync.Mutex
)

func StartGlobalClock() {
	clockMu.Lock()
	defer clockMu.Unlock()

	if globalCancel != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	globalCancel = cancel
	globalTime.Store(time.Now().UnixNano())

	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				globalTime.Store(time.Now().UnixNano())
			case <-ctx.Done():
				return
			}
		}
	}()
}

func StopGlobalClock() {
	clockMu.Lock()
	defer clockMu.Unlock()

	if globalCancel != nil {
		globalCancel()
		globalCancel = nil
	}
}

func GetNow() int64 {
	return globalTime.Load()
}
