package bithumb_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

// issue #6: 빗썸이 HTTP 200으로 오류 봉투를 돌려주면 주문·출금·조회 호출이
// 0값 성공으로 보이면 안 됩니다. 거래소가 거부한 요청이 성공처럼 보이는 것이
// 원래 버그였습니다.
func TestHTTP200ErrorEnvelope_ReturnsExchangeError(t *testing.T) {
	const body = `{"error":{"name":"insufficient_funds_ask","message":"denied"}}`

	tests := []struct {
		name       string
		call       func(context.Context, *bithumb.Client) (any, error)
		wantResult any
	}{
		{
			name: "PlaceOrder",
			call: func(ctx context.Context, c *bithumb.Client) (any, error) {
				return c.PlaceOrder(ctx, bithumb.PlaceOrderRequest{Market: "KRW-BTC"})
			},
			wantResult: bithumb.PlaceOrderResponse{},
		},
		{
			name: "GetIndividualOrder",
			call: func(ctx context.Context, c *bithumb.Client) (any, error) {
				return c.GetIndividualOrder(ctx, "order-uuid")
			},
			wantResult: bithumb.GetIndividualOrderResponse{},
		},
		{
			name: "WithdrawDigitalAsset",
			call: func(ctx context.Context, c *bithumb.Client) (any, error) {
				return c.WithdrawDigitalAsset(ctx, bithumb.WithdrawDigitalAssetRequest{
					Currency: "BTC",
					NetType:  "BTC",
					Amount:   "0.001",
					Address:  "test-address",
				})
			},
			wantResult: (*bithumb.WithdrawDigitalAssetResponse)(nil),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				if _, err := io.WriteString(w, body); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer srv.Close()

			c := bithumb.NewClient("k", "s")
			c.BaseUrl = srv.URL

			res, err := tt.call(context.Background(), c)
			if err == nil {
				t.Fatalf("HTTP 200 error envelope returned nil error (result=%#v)", res)
			}
			var apiErr bithumb.ErrorResponse
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T (%v), want bithumb.ErrorResponse", err, err)
			}
			if apiErr.ErrorInfo.Name != "insufficient_funds_ask" || apiErr.ErrorInfo.Message != "denied" {
				t.Fatalf("error details = %+v, want name=insufficient_funds_ask message=denied", apiErr.ErrorInfo)
			}
			if !strings.Contains(err.Error(), "insufficient_funds_ask") || !strings.Contains(err.Error(), "denied") {
				t.Fatalf("error text = %q, want exchange name and message", err.Error())
			}
			if !reflect.DeepEqual(res, tt.wantResult) {
				t.Fatalf("result = %#v, want zero value %#v", res, tt.wantResult)
			}
		})
	}
}

func TestHTTP200NormalObjectWithErrorText_DecodesSuccessfully(t *testing.T) {
	const orderFields = `"order_id":"order-error-1","market":"KRW-BTC","side":"bid","order_type":"limit","created_at":"2024-01-15T00:00:00"`
	want := bithumb.PlaceOrderResponse{
		OrderId:   "order-error-1",
		Market:    "KRW-BTC",
		Side:      "bid",
		OrderType: "limit",
		CreatedAt: "2024-01-15T00:00:00",
	}

	tests := []struct {
		name string
		body string
	}{
		{"error text in values", `{` + orderFields + `}`},
		{"error null", `{"error":null,` + orderFields + `}`},
		{"error string", `{"error":"none",` + orderFields + `}`},
		{"error array", `{"error":[],` + orderFields + `}`},
		{"error empty object", `{"error":{},` + orderFields + `}`},
		{"error non-envelope object", `{"error":{"foo":"bar"},` + orderFields + `}`},
		{"error empty fields", `{"error":{"name":"","message":""},` + orderFields + `}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				if _, err := io.WriteString(w, tt.body); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer srv.Close()

			c := bithumb.NewClient("k", "s")
			c.BaseUrl = srv.URL

			got, err := c.PlaceOrder(context.Background(), bithumb.PlaceOrderRequest{Market: "KRW-BTC"})
			if err != nil {
				t.Fatalf("PlaceOrder error = %v", err)
			}
			if got != want {
				t.Fatalf("PlaceOrder = %+v, want %+v", got, want)
			}
		})
	}
}

func TestHTTP200NormalArrayResponse_DecodesSuccessfully(t *testing.T) {
	const body = `[{"market":"ERROR-KRW","korean_name":"오류","english_name":"error"},{"market":"KRW-BTC","korean_name":"비트코인","english_name":"Bitcoin"}]`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer srv.Close()

	c := bithumb.NewClient("k", "s")
	c.BaseUrl = srv.URL

	got, err := c.ListMarketCodes(context.Background(), false)
	if err != nil {
		t.Fatalf("ListMarketCodes error = %v", err)
	}
	want := bithumb.ListMarketCodesResponse{
		{Market: "ERROR-KRW", KoreanName: "오류", EnglishName: "error"},
		{Market: "KRW-BTC", KoreanName: "비트코인", EnglishName: "Bitcoin"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListMarketCodes = %+v, want %+v", got, want)
	}
}
