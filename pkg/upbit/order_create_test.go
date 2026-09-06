package upbit

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNewOrder_BodyPOST_ValidJSONBody_WithAuth(t *testing.T) {
	var captured *http.Request
	var bodyBytes []byte
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		return newResponse(http.StatusOK, `{"market":"KRW-BTC","uuid":"order-uuid-1","side":"bid","ord_type":"limit","price":"50000.0","state":"wait","created_at":"2023-01-01T00:00:00","volume":"0.001","remaining_volume":"0.001","executed_volume":"0.0","reserved_fee":"0.0","remaining_fee":"0.0","paid_fee":"0.0","locked":"0.0","trades_count":0}`), nil
	})

	order, err := c.NewOrder(context.Background(), &NewOrderRequest{
		Market:  "KRW-BTC",
		Side:    "bid",
		OrdType: "limit",
		Volume:  "0.001",
		Price:   "50000.0",
	})
	if err != nil {
		t.Fatalf("NewOrder returned error: %v", err)
	}
	if order.Uuid != "order-uuid-1" || order.State != "wait" {
		t.Fatalf("decoded order mismatch: %+v", order)
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodPost {
		t.Fatalf("method mismatch: got=%s", captured.Method)
	}
	if captured.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("content-type mismatch: got=%q", captured.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(captured.Header.Get("Authorization"), "Bearer ") {
		t.Fatalf("expected Authorization header, got=%q", captured.Header.Get("Authorization"))
	}
	if !json.Valid(bodyBytes) {
		t.Fatalf("body is not valid JSON: %s", bodyBytes)
	}
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	for key, want := range map[string]any{
		"market":   "KRW-BTC",
		"side":     "bid",
		"ord_type": "limit",
		"volume":   "0.001",
		"price":    "50000.0",
	} {
		if got := body[key]; got != want {
			t.Fatalf("body field %q = %v, want %v (body=%s)", key, got, want, bodyBytes)
		}
	}
}
