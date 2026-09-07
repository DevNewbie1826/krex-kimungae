package gzipclient

import (
	"io"
	"testing"
)

// Measure the real response Close, not RoundTrip or decompression. Preparing
// batches with the timer stopped keeps timer transitions out of each Close.
func BenchmarkPerfGzipClose(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
		read bool
		full bool
	}{
		{"unread", 256, false, false},
		{"small-full", 256, true, true},
		{"large-partial", 256 << 10, true, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			_, data := perfGzipData(b, tc.size)
			const batch = 64
			var fixtures [batch]*perfGzipFixture
			var bodies [batch]io.ReadCloser
			for i := range fixtures {
				fixtures[i] = perfGzipSetup(data, true)
			}
			scratch := make([]byte, 4096)
			b.ReportAllocs()
			b.ResetTimer()
			b.StopTimer()
			for completed := 0; completed < b.N; {
				count := min(batch, b.N-completed)
				for i := range count {
					body := fixtures[i].open(b)
					bodies[i] = body
					if !tc.read {
						continue
					}
					for {
						_, err := body.Read(scratch)
						if err != nil && err != io.EOF {
							b.Fatal(err)
						}
						if !tc.full || err == io.EOF {
							break
						}
					}
				}
				b.StartTimer()
				for _, body := range bodies[:count] {
					if err := body.Close(); err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				completed += count
			}
		})
	}
}
