package common

import (
	"net/http"
	"testing"
)

func TestResponseDecodeSmallBodyAllocationBudget(t *testing.T) {
	// Given a warmed response path, excluding request construction from the budget.
	payload := perfResponsePayload(11)
	client := perfResponseClient(payload, int64(len(payload)), false, false)
	req, err := http.NewRequest(http.MethodGet, "https://api.test/orders", nil)
	if err != nil {
		t.Fatal(err)
	}

	// When repeatedly decoding small successful exchange-shaped responses.
	allocs := testing.AllocsPerRun(100, func() {
		var out []perfResponseResult
		if err := client.send(req, &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != 11 || out[10].Symbol != "BTC-USDT" {
			t.Fatalf("incomplete response: %+v", out)
		}
		perfResponseSink = out
	})

	// Race instrumentation adds allocations; keep headroom below the measured
	// streaming Decoder baseline (30 with -race, 26 without).
	if allocs > 27 {
		t.Fatalf("small response allocations = %.0f, want <= 27", allocs)
	}
	t.Logf("small response allocations = %.0f", allocs)
}
