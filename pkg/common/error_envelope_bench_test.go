package common

import (
	"strings"
	"testing"
)

func runErrorEnvelopeBenchmark(b *testing.B, body []byte, want bool) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := isErrorEnvelope(body); got != want {
			b.Fatalf("isErrorEnvelope = %v, want %v", got, want)
		}
	}
}

func BenchmarkErrorEnvelopeLargeObjectNoError(b *testing.B) {
	body := []byte(`{"status":0,"msg":"ok","padding":"` + strings.Repeat("x", 1536<<10) + `"}`)
	runErrorEnvelopeBenchmark(b, body, false)
}

func BenchmarkErrorEnvelopeLargeArray(b *testing.B) {
	row := `{"symbol":"BTCUSDT","price":"50000.10"},`
	body := []byte("[" + strings.TrimSuffix(strings.Repeat(row, (1536<<10)/len(row)+1), ",") + "]")
	runErrorEnvelopeBenchmark(b, body, false)
}

func BenchmarkErrorEnvelopeLargeObjectWithErrorText(b *testing.B) {
	body := []byte(`{"status":0,"msg":"ok","padding":"` + strings.Repeat("x", 1536<<10) + `","note":"error"}`)
	runErrorEnvelopeBenchmark(b, body, false)
}

func BenchmarkErrorEnvelopeLargeStringBeforeError(b *testing.B) {
	body := []byte(`{"padding":"` + strings.Repeat("x", 1536<<10) + `","note":"error","error":{"name":"denied","message":"m"}}`)
	runErrorEnvelopeBenchmark(b, body, true)
}

func BenchmarkErrorEnvelopeLargeNestedObjectBeforeError(b *testing.B) {
	body := []byte(`{"data":{"padding":"` + strings.Repeat("x", 1536<<10) + `","note":"error"},"error":{"name":"denied","message":"m"}}`)
	runErrorEnvelopeBenchmark(b, body, true)
}

func BenchmarkErrorEnvelopeLargeNestedArrayOfObjectsBeforeError(b *testing.B) {
	row := `{"symbol":"BTCUSDT","price":"50000.10"},`
	body := []byte(`{"data":[` + strings.TrimSuffix(strings.Repeat(row, (1536<<10)/len(row)+1), ",") + `],"error":{}}`)
	runErrorEnvelopeBenchmark(b, body, true)
}

func BenchmarkErrorEnvelopeLargeNestedNumberArrayBeforeError(b *testing.B) {
	row := `1,`
	body := []byte(`{"data":[` + strings.TrimSuffix(strings.Repeat(row, (1536<<10)/len(row)+1), ",") + `],"error":{}}`)
	runErrorEnvelopeBenchmark(b, body, true)
}
