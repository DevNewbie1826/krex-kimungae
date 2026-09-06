package bithumb

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goccy/go-json"
)

func TestPlaceOrder_BodyPOST_CapturedBodyAndAuth(t *testing.T) {
	var capturedBody string
	var authHeader, contentType string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		capturedBody = string(b)
		authHeader = req.Header.Get("Authorization")
		contentType = req.Header.Get("Content-Type")
		return newResponse(http.StatusOK, `{"order_id":"ord-1","market":"KRW-BTC","side":"bid","order_type":"limit","created_at":"2024-01-15T00:00:00"}`), nil
	})

	resp, err := client.PlaceOrder(context.Background(), PlaceOrderRequest{
		Market:    "KRW-BTC",
		Side:      SideBid,
		Price:     "50000000",
		Volume:    "0.001",
		OrderType: OrderTypeLimit,
	})
	if err != nil {
		t.Fatalf("PlaceOrder returned error: %v", err)
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type mismatch: got=%q", contentType)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(capturedBody), &body); err != nil {
		t.Fatalf("captured body is not valid JSON: %v (body=%q)", err, capturedBody)
	}
	if body["market"] != "KRW-BTC" || body["side"] != "bid" || body["price"] != "50000000" ||
		body["volume"] != "0.001" || body["order_type"] != "limit" {
		t.Errorf("captured body fields mismatch: %v", body)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing auth header on POST: got=%q", authHeader)
	}
	verifyJWTSignature(t, strings.TrimPrefix(authHeader, "Bearer "), "test-secret-key")
	if resp.OrderId != "ord-1" || resp.Market != "KRW-BTC" {
		t.Errorf("decoded order response mismatch: %+v", resp)
	}
}
