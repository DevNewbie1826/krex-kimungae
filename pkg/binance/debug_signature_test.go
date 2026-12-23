package binance_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func TestDebugOutput_MasksBinanceSignature(t *testing.T) {
	// Given: a local server that captures the signed query exactly as sent.
	queries := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	var log bytes.Buffer
	c := binance.NewClient("made-up-key", "made-up-secret",
		binance.WithBaseURL(srv.URL),
		binance.WithDebug(&log),
	)

	// When
	if _, err := c.GetAccountInfo(context.Background(), nil); err != nil {
		t.Fatalf("GetAccountInfo: %v", err)
	}
	gotQuery := <-queries

	// Then: the server received a real 64-hex signature, but the debug log masks it.
	signature := ""
	for _, part := range strings.Split(gotQuery, "&") {
		if rawKey, value, ok := strings.Cut(part, "="); ok && rawKey == "signature" {
			signature = value
		}
	}
	if len(signature) != 64 {
		t.Fatalf("server did not receive a 64-hex signature: %q", gotQuery)
	}
	if _, err := hex.DecodeString(signature); err != nil {
		t.Fatalf("server signature is not hex: %q (%v)", signature, err)
	}

	logged := log.String()
	if strings.Contains(logged, signature) {
		t.Fatalf("debug output leaked the signature %q:\n%s", signature, logged)
	}
	if !strings.Contains(logged, "signature=[redacted]") {
		t.Fatalf("debug output did not mask signature:\n%s", logged)
	}
	for _, kept := range []string{"timestamp=", "recvWindow="} {
		if !strings.Contains(logged, kept) {
			t.Fatalf("debug output lost non-credential parameter %q:\n%s", kept, logged)
		}
	}
}
