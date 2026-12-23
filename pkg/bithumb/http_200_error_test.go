package bithumb_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

func newBithumbServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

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
			srv := newBithumbServer(t, http.StatusOK, body)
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

// issue #6/#24: top-level error 객체는 키 순서·내부 키·빈 값·숫자 name과
// 무관하게 거래소 오류로 처리되어야 합니다.
func TestHTTP200ErrorEnvelope_ErrorShapes_ReturnExchangeError(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantName    string
		wantMessage string
	}{
		{"error first", `{"error":{"name":"denied","message":"m"}}`, "denied", "m"},
		{"error not first", `{"status":"fail","error":{"name":"denied","message":"m"}}`, "denied", "m"},
		{"inner extra key", `{"error":{"code":1,"name":"denied","message":"m"}}`, "denied", "m"},
		{"empty name", `{"error":{"name":"","message":"m"}}`, "", "m"},
		{"numeric name", `{"error":{"name":404,"message":"m"}}`, "404", "m"},
		{"empty error object", `{"error":{}}`, "", ""},
		{"empty name and message", `{"error":{"name":"","message":""}}`, "", ""},
		{"error not first whitespace", `{"status":"fail", "error" : { "message":"m", "name":"denied" }}`, "denied", "m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newBithumbServer(t, http.StatusOK, tt.body)
			c := bithumb.NewClient("k", "s")
			c.BaseUrl = srv.URL

			res, err := c.GetIndividualOrder(context.Background(), "order-uuid")
			if err == nil {
				t.Fatalf("HTTP 200 error envelope returned nil error (result=%+v)", res)
			}
			var apiErr bithumb.ErrorResponse
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T (%v), want bithumb.ErrorResponse", err, err)
			}
			if apiErr.ErrorInfo.Name != tt.wantName || apiErr.ErrorInfo.Message != tt.wantMessage {
				t.Fatalf("error details = %+v, want name=%q message=%q", apiErr.ErrorInfo, tt.wantName, tt.wantMessage)
			}
			wantText := fmt.Sprintf("API 에러: %s (코드: %s)", tt.wantMessage, tt.wantName)
			if apiErr.Error() != wantText {
				t.Fatalf("error text = %q, want %q", apiErr.Error(), wantText)
			}
			if !strings.Contains(err.Error(), wantText) {
				t.Fatalf("wrapped error text = %q, want %q", err.Error(), wantText)
			}
			if !reflect.DeepEqual(res, bithumb.GetIndividualOrderResponse{}) {
				t.Fatalf("result = %+v, want zero value", res)
			}
		})
	}
}

// issue #24: 비2xx 응답에서도 숫자 name, 빈 name/message, 첫 키가 아닌 error를
// ErrorResponse로 보존해야 합니다.
func TestHTTP400ErrorEnvelope_Issue24_ReturnsExchangeError(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantName    string
		wantMessage string
	}{
		{"numeric name", `{"error":{"name":404,"message":"denied"}}`, "404", "denied"},
		{"empty name and message", `{"error":{"name":"","message":""}}`, "", ""},
		{"empty error object", `{"error":{}}`, "", ""},
		{"error not first", `{"data":1,"error":{"name":"x","message":"denied"}}`, "x", "denied"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newBithumbServer(t, http.StatusBadRequest, tt.body)
			c := bithumb.NewClient("k", "s")
			c.BaseUrl = srv.URL

			res, err := c.ListMarketCodes(context.Background(), false)
			if res != nil || err == nil {
				t.Fatalf("ListMarketCodes = (%v, %v), want (nil, error)", res, err)
			}
			var apiErr bithumb.ErrorResponse
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T (%v), want bithumb.ErrorResponse", err, err)
			}
			if apiErr.ErrorInfo.Name != tt.wantName || apiErr.ErrorInfo.Message != tt.wantMessage {
				t.Fatalf("error details = %+v, want name=%q message=%q", apiErr.ErrorInfo, tt.wantName, tt.wantMessage)
			}
			wantText := fmt.Sprintf("API 에러: %s (코드: %s)", tt.wantMessage, tt.wantName)
			if apiErr.Error() != wantText {
				t.Fatalf("error text = %q, want %q", apiErr.Error(), wantText)
			}
		})
	}
}

func TestHTTP200NormalObjectWithErrorText_DecodesSuccessfully(t *testing.T) {
	const orderFields = `"market":"KRW-BTC","side":"bid","order_type":"limit","created_at":"2024-01-15T00:00:00"`
	orderWithID := func(id string) string {
		return `{"order_id":"` + id + `",` + orderFields + `}`
	}
	wantWithID := func(id string) bithumb.PlaceOrderResponse {
		return bithumb.PlaceOrderResponse{
			OrderId:   id,
			Market:    "KRW-BTC",
			Side:      "bid",
			OrderType: "limit",
			CreatedAt: "2024-01-15T00:00:00",
		}
	}

	tests := []struct {
		name string
		body string
		want bithumb.PlaceOrderResponse
	}{
		{"error text in values", orderWithID("order-error-1"), wantWithID("order-error-1")},
		{"error text exact value", orderWithID("error"), wantWithID("error")},
		{"error null", `{"error":null,"order_id":"order-1",` + orderFields + `}`, wantWithID("order-1")},
		{"error string", `{"error":"none","order_id":"order-1",` + orderFields + `}`, wantWithID("order-1")},
		{"error string error", `{"error":"error","order_id":"order-1",` + orderFields + `}`, wantWithID("order-1")},
		{"error array", `{"error":[],"order_id":"order-1",` + orderFields + `}`, wantWithID("order-1")},
		{"error array with object", `{"error":[{"name":"x"}],"order_id":"order-1",` + orderFields + `}`, wantWithID("order-1")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newBithumbServer(t, http.StatusOK, tt.body)
			c := bithumb.NewClient("k", "s")
			c.BaseUrl = srv.URL

			got, err := c.PlaceOrder(context.Background(), bithumb.PlaceOrderRequest{Market: "KRW-BTC"})
			if err != nil {
				t.Fatalf("PlaceOrder error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("PlaceOrder = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHTTP200NormalArrayResponse_DecodesSuccessfully(t *testing.T) {
	const body = `[{"market":"ERROR-KRW","korean_name":"오류","english_name":"error"},{"market":"KRW-BTC","korean_name":"비트코인","english_name":"Bitcoin"}]`

	srv := newBithumbServer(t, http.StatusOK, body)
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
