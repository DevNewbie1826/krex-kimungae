package ws

import (
	"sync"
	"sync/atomic"
	"time"
)

var (
	globalTime atomic.Int64
	once       sync.Once
)

func StartGlobalClock() {
	once.Do(func() {
		globalTime.Store(time.Now().UnixNano())

		go func() {
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()

			for {
				select {
				case <-ticker.C:
					globalTime.Store(time.Now().UnixNano())
				}
			}
		}()
	})
}

func GetNow() int64 {
	return globalTime.Load()
}
