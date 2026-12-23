package binance_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func TestGetAccountInfo_TransportErrorRedactsSignature(t *testing.T) {
	captured := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case captured <- r.URL.RawQuery:
		default:
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijack unsupported", http.StatusInternalServerError)
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			return
		}
		_ = conn.Close()
	}))
	defer srv.Close()

	c := binance.NewClient("made-up-key", "made-up-secret", binance.WithBaseURL(srv.URL))
	_, err := c.GetAccountInfo(context.Background(), nil)
	if err == nil {
		t.Fatal("GetAccountInfo error = nil, want transport failure")
	}

	var rawQuery string
	select {
	case rawQuery = <-captured:
	default:
		t.Fatal("test server did not receive the request")
	}
	values, parseErr := url.ParseQuery(rawQuery)
	if parseErr != nil {
		t.Fatalf("parse captured query: %v", parseErr)
	}
	signature := values.Get("signature")
	if len(signature) != 64 {
		t.Fatalf("captured signature length = %d, want 64 (query=%q)", len(signature), rawQuery)
	}

	got := err.Error()
	if strings.Contains(got, signature) {
		t.Fatalf("error leaked signature %s: %s", signature, got)
	}
	if !strings.Contains(got, "signature=[redacted]") {
		t.Fatalf("error missing redacted signature: %s", got)
	}
	if !strings.Contains(got, "timestamp=") || !strings.Contains(got, "recvWindow=") {
		t.Fatalf("error lost non-sensitive params: %s", got)
	}
}
