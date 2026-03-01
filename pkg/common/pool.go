package common

import (
	"strings"
	"sync"
)

var builderPool = sync.Pool{
	New: func() any {
		b := &strings.Builder{}
		b.Grow(1024) // 1KB 사전 할당
		return b
	},
}

func getBuilder() *strings.Builder {
	b := builderPool.Get().(*strings.Builder)
	b.Reset()
	return b
}

func putBuilder(b *strings.Builder) {
	if b.Cap() <= 1024 {
		builderPool.Put(b)
	}
}
