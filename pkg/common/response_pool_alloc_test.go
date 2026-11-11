package common

import (
	"net/http"
	"testing"
)

// The pooled body buffer exists to stop each response from growing a fresh
// buffer for the whole body; this pins that saving on a 13 KiB response.
func TestResponseSendReusesBodyBuffer(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("sync.Pool drops items at random under the race detector, so allocation volume is not representative")
	}
	payload := perfResponsePayloadSized(13 * 1024)
	client := perfResponseClient(payload, int64(len(payload)), false, false)
	req, err := http.NewRequest(http.MethodGet, "https://api.test/orders", nil)
	if err != nil {
		t.Fatal(err)
	}

	result := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var out []perfResponseResult
			if err := client.send(req, &out); err != nil {
				b.Fatal(err)
			}
			perfResponseSink = out
		}
	})

	perResponse := result.AllocedBytesPerOp()
	t.Logf("allocated bytes per 13 KiB response = %d", perResponse)
	if perResponse > responseBodyBufferBudget {
		t.Fatalf("allocated bytes per 13 KiB response = %d, want <= %d", perResponse, responseBodyBufferBudget)
	}
}

// Measured without -race: master 8a73859 allocates 64613 bytes per response,
// the pooled buffer 37188.
const responseBodyBufferBudget = 48 << 10
