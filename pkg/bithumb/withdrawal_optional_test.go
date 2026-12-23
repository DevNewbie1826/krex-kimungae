package bithumb_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

func TestWithdrawDigitalAsset_OptionalFields(t *testing.T) {
	baseReq := bithumb.WithdrawDigitalAssetRequest{
		Currency: "BTC",
		NetType:  "BTC",
		Amount:   "0.000001",
		Address:  "withdraw-address",
	}
	requiredFields := map[string]string{
		"currency": "BTC",
		"net_type": "BTC",
		"amount":   "0.000001",
		"address":  "withdraw-address",
	}

	t.Run("required fields only omits all optional fields", func(t *testing.T) {
		body := captureWithdrawRequestBody(t, baseReq)
		if !reflect.DeepEqual(body, requiredFields) {
			t.Fatalf("request body = %v, want %v", body, requiredFields)
		}
	})

	t.Run("filled subset includes only filled optional fields", func(t *testing.T) {
		req := baseReq
		req.SecondaryAddress = "memo-1"
		req.ReceiverType = "individual"
		req.ReceiverCorpEnName = "corp-en"

		want := map[string]string{
			"currency":              "BTC",
			"net_type":              "BTC",
			"amount":                "0.000001",
			"address":               "withdraw-address",
			"secondary_address":     "memo-1",
			"receiver_type":         "individual",
			"receiver_corp_en_name": "corp-en",
		}
		body := captureWithdrawRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})

	t.Run("all fields filled includes every field", func(t *testing.T) {
		req := baseReq
		req.SecondaryAddress = "memo-1"
		req.ExchangeName = "exchange-x"
		req.ReceiverType = "individual"
		req.ReceiverKoName = "receiver-ko"
		req.ReceiverEnName = "receiver-en"
		req.ReceiverCorpKoName = "corp-ko"
		req.ReceiverCorpEnName = "corp-en"

		want := map[string]string{
			"currency":              "BTC",
			"net_type":              "BTC",
			"amount":                "0.000001",
			"address":               "withdraw-address",
			"secondary_address":     "memo-1",
			"exchange_name":         "exchange-x",
			"receiver_type":         "individual",
			"receiver_ko_name":      "receiver-ko",
			"receiver_en_name":      "receiver-en",
			"receiver_corp_ko_name": "corp-ko",
			"receiver_corp_en_name": "corp-en",
		}
		body := captureWithdrawRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})
}

func TestPlaceOrder_OptionalFields(t *testing.T) {
	t.Run("market order with empty price and volume omits both", func(t *testing.T) {
		req := bithumb.PlaceOrderRequest{
			Market:    "KRW-BTC",
			Side:      bithumb.SideBid,
			OrderType: bithumb.OrderTypeMarket,
		}
		want := map[string]string{
			"market":     "KRW-BTC",
			"side":       "bid",
			"order_type": "market",
		}
		body := capturePlaceOrderRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})

	t.Run("limit order with price and volume includes both", func(t *testing.T) {
		req := bithumb.PlaceOrderRequest{
			Market:    "KRW-BTC",
			Side:      bithumb.SideBid,
			Price:     "50000000",
			Volume:    "0.001",
			OrderType: bithumb.OrderTypeLimit,
		}
		want := map[string]string{
			"market":     "KRW-BTC",
			"side":       "bid",
			"price":      "50000000",
			"volume":     "0.001",
			"order_type": "limit",
		}
		body := capturePlaceOrderRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})

	t.Run("only price set omits empty volume", func(t *testing.T) {
		req := bithumb.PlaceOrderRequest{
			Market:    "KRW-BTC",
			Side:      bithumb.SideBid,
			Price:     "50000000",
			OrderType: bithumb.OrderTypePrice,
		}
		want := map[string]string{
			"market":     "KRW-BTC",
			"side":       "bid",
			"price":      "50000000",
			"order_type": "price",
		}
		body := capturePlaceOrderRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})

	t.Run("only volume set omits empty price", func(t *testing.T) {
		req := bithumb.PlaceOrderRequest{
			Market:    "KRW-BTC",
			Side:      bithumb.SideAsk,
			Volume:    "0.001",
			OrderType: bithumb.OrderTypeMarket,
		}
		want := map[string]string{
			"market":     "KRW-BTC",
			"side":       "ask",
			"volume":     "0.001",
			"order_type": "market",
		}
		body := capturePlaceOrderRequestBody(t, req)
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("request body = %v, want %v", body, want)
		}
	})
}

func TestWithdrawDigitalAsset_ResponseAndErrorUnchanged(t *testing.T) {
	req := bithumb.WithdrawDigitalAssetRequest{
		Currency: "BTC",
		NetType:  "BTC",
		Amount:   "0.000001",
		Address:  "withdraw-address",
	}

	t.Run("success response decoded", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Errorf("read request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"type":"withdraw","uuid":"withdraw-1","currency":"BTC","net_type":"BTC","state":"accepted","amount":"0.000001","fee":"0.0000001","txid":"tx-1"}`)
		}))
		t.Cleanup(server.Close)

		client := bithumb.NewClient("test-api-key", "test-secret-key")
		client.BaseUrl = server.URL
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		got, err := client.WithdrawDigitalAsset(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		want := &bithumb.WithdrawDigitalAssetResponse{
			Type: "withdraw", UUID: "withdraw-1", Currency: "BTC", NetType: "BTC",
			State: "accepted", Amount: "0.000001", Fee: "0.0000001", Txid: "tx-1",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("response = %#v, want %#v", got, want)
		}
	})

	t.Run("exchange error returned unchanged", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Errorf("read request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"invalid address","name":"invalid_address"}}`)
		}))
		t.Cleanup(server.Close)

		client := bithumb.NewClient("test-api-key", "test-secret-key")
		client.BaseUrl = server.URL
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := client.WithdrawDigitalAsset(ctx, req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		var apiErr bithumb.ErrorResponse
		if !errors.As(err, &apiErr) {
			t.Fatalf("error = %T (%v), want bithumb.ErrorResponse", err, err)
		}
		if apiErr.ErrorInfo.Name != "invalid_address" || apiErr.ErrorInfo.Message != "invalid address" {
			t.Fatalf("error = %+v, want name=invalid_address message=invalid address", apiErr.ErrorInfo)
		}
	})
}

func captureWithdrawRequestBody(t *testing.T, req bithumb.WithdrawDigitalAssetRequest) map[string]string {
	t.Helper()
	return captureJSONRequestBody(t, "/v1/withdraws/coin", `{"uuid":"withdraw-1","amount":"0.000001","fee":"0.0000001"}`,
		func(ctx context.Context, c *bithumb.Client) error {
			_, err := c.WithdrawDigitalAsset(ctx, req)
			return err
		})
}

func capturePlaceOrderRequestBody(t *testing.T, req bithumb.PlaceOrderRequest) map[string]string {
	t.Helper()
	return captureJSONRequestBody(t, "/v2/orders", `{"order_id":"ord-1","market":"KRW-BTC","side":"bid","order_type":"limit","created_at":"2024-01-15T00:00:00"}`,
		func(ctx context.Context, c *bithumb.Client) error {
			_, err := c.PlaceOrder(ctx, req)
			return err
		})
}

func captureJSONRequestBody(t *testing.T, wantPath, responseBody string, call func(context.Context, *bithumb.Client) error) map[string]string {
	t.Helper()
	bodyCh := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != wantPath {
			t.Errorf("request = %s %s, want POST %s", r.Method, r.URL.Path, wantPath)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		bodyCh <- string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, responseBody)
	}))
	t.Cleanup(server.Close)

	client := bithumb.NewClient("test-api-key", "test-secret-key")
	client.BaseUrl = server.URL
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := call(ctx, client); err != nil {
		t.Fatal(err)
	}

	var raw string
	select {
	case raw = <-bodyCh:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	var body map[string]string
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("decode request body %q: %v", raw, err)
	}
	return body
}
