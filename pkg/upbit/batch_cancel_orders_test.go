package upbit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func TestBatchCancelOrdersQuery_UsesExcludedPairsKey(t *testing.T) {
	var gotMethod, gotPath, gotRawQuery, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":{"uuid-1":"canceled"},"failed":{}}`))
	}))
	defer srv.Close()

	client := upbit.NewClient("made-up-access-key", "made-up-secret-key")
	client.BaseUrl = srv.URL

	resp, err := client.BatchCancelOrders(context.Background(), &upbit.BatchCancelOrdersRequest{
		QuoteCurrencies: "KRW",
		CancelSide:      "bid",
		Count:           10,
		OrderBy:         "desc",
		Pairs:           "KRW-BTC,KRW-ETH",
		ExcludePairs:    "KRW-BTC",
	})
	if err != nil {
		t.Fatalf("BatchCancelOrders returned error: %v", err)
	}

	if gotMethod != http.MethodDelete || gotPath != "/v1/orders/open" {
		t.Fatalf("request target mismatch: method=%q path=%q", gotMethod, gotPath)
	}
	if !strings.HasPrefix(gotAuth, "Bearer ") {
		t.Fatalf("expected Bearer Authorization header, got %q", gotAuth)
	}

	query, err := url.ParseQuery(gotRawQuery)
	if err != nil {
		t.Fatalf("parse raw query %q: %v", gotRawQuery, err)
	}
	for key, want := range map[string]string{
		"quote_currencies": "KRW",
		"cancel_side":      "bid",
		"count":            "10",
		"order_by":         "desc",
		"pairs":            "KRW-BTC,KRW-ETH",
		"excluded_pairs":   "KRW-BTC",
	} {
		if got := query.Get(key); got != want {
			t.Fatalf("query %q = %q, want %q (raw query %q)", key, got, want, gotRawQuery)
		}
	}
	if values, ok := query["exclude_pairs"]; ok {
		t.Fatalf("query must not contain exclude_pairs, got %v (raw query %q)", values, gotRawQuery)
	}

	if resp == nil {
		t.Fatal("expected decoded response")
	}
	if got, ok := resp.Success["uuid-1"].(string); !ok || got != "canceled" {
		t.Fatalf("decoded success mismatch: %#v", resp.Success)
	}
}

func TestBatchCancelOrdersRequestJSON_UsesExcludedPairsKey(t *testing.T) {
	raw, err := json.Marshal(upbit.BatchCancelOrdersRequest{ExcludePairs: "KRW-BTC"})
	if err != nil {
		t.Fatalf("json.Marshal returned error: %v", err)
	}
	if !strings.Contains(string(raw), `"excluded_pairs":"KRW-BTC"`) {
		t.Fatalf("JSON must contain excluded_pairs key, got %s", raw)
	}
	if strings.Contains(string(raw), `"exclude_pairs"`) {
		t.Fatalf("JSON must not contain exclude_pairs key, got %s", raw)
	}
}
