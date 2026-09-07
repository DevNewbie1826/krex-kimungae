//go:build !race

package gzipclient

import "testing"

// Race instrumentation intentionally discards sync.Pool entries. Allocation
// budgets measure the warmed normal build; lifecycle tests also run under race.
func TestPerfGzipWarmedAllocations(t *testing.T) {
	_, data := perfGzipData(t, 256)
	f := perfGzipSetup(data, true)
	scratch := make([]byte, 4096)
	allocs := testing.AllocsPerRun(1000, func() {
		body := f.open(t)
		if n := perfGzipConsume(t, body, scratch, false); n != 256 {
			t.Fatalf("decoded %d bytes", n)
		}
	})
	t.Logf("warmed full read/close allocations: %.2f", allocs)
	// Only the publicly exposed wrapper may allocate; never pool that wrapper.
	if allocs > 1 {
		t.Fatalf("warmed gzip read/close allocated %.2f times, want <= 1", allocs)
	}
}
