package binance_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func TestDefaultClientDoesNotFollowRedirectWithAPIKey(t *testing.T) {
	var targetHits atomic.Int32
	var targetAPIKey atomic.Value

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		targetAPIKey.Store(r.Header.Get("X-MBX-APIKEY"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/other-host", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	c := binance.NewClient("made-up-key", "made-up-secret", binance.WithBaseURL(origin.URL))
	_, err := c.GetAccountInfo(context.Background(), nil)
	if err == nil {
		t.Fatal("default client followed redirect: err = nil, want error")
	}
	if !strings.Contains(err.Error(), "상태 코드 307") {
		t.Fatalf("err = %v, want error containing 상태 코드 307", err)
	}
	if hits := targetHits.Load(); hits != 0 {
		t.Fatalf("redirect target received %d request(s), want 0", hits)
	}
	if key, _ := targetAPIKey.Load().(string); key != "" {
		t.Fatalf("redirect target received X-MBX-APIKEY %q, want no request", key)
	}
}

func TestCallerHTTPClientRedirectPolicyPreserved(t *testing.T) {
	var targetHits atomic.Int32

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/other-host", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	c := binance.NewClient("made-up-key", "made-up-secret", binance.WithBaseURL(origin.URL))
	c.HttpClient = &http.Client{}

	if _, err := c.GetAccountInfo(context.Background(), nil); err != nil {
		t.Fatalf("GetAccountInfo with caller HttpClient returned error: %v", err)
	}
	if hits := targetHits.Load(); hits != 1 {
		t.Fatalf("redirect target received %d request(s), want 1", hits)
	}
}
