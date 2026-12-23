package upbit_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func newUpbitJSONServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func assertZeroResult(t *testing.T, res any) {
	t.Helper()
	v := reflect.ValueOf(res)
	if !v.IsValid() || (v.Kind() == reflect.Ptr && v.IsNil()) {
		return
	}
	if v.Kind() != reflect.Ptr {
		t.Fatalf("result type = %T, want pointer", res)
	}
	if !reflect.DeepEqual(res, reflect.New(v.Elem().Type()).Interface()) {
		t.Fatalf("result = %#v, want zero value", res)
	}
}

func TestHTTP200ErrorEnvelope_ReturnsExchangeError(t *testing.T) {
	const body = `{"error":{"message":"denied","name":"insufficient_funds_ask"}}`

	tests := []struct {
		name string
		call func(context.Context, *upbit.Client) (any, error)
	}{
		{
			name: "NewOrder",
			call: func(ctx context.Context, c *upbit.Client) (any, error) {
				return c.NewOrder(ctx, &upbit.NewOrderRequest{Market: "KRW-BTC", Side: "bid", OrdType: "limit"})
			},
		},
		{
			name: "GetOrder",
			call: func(ctx context.Context, c *upbit.Client) (any, error) {
				return c.GetOrder(ctx, &upbit.GetOrderRequest{Uuid: "order-uuid"})
			},
		},
		{
			name: "Withdraw",
			call: func(ctx context.Context, c *upbit.Client) (any, error) {
				return c.Withdraw(ctx, &upbit.WithdrawRequest{
					Currency: "BTC",
					NetType:  "BTC",
					Amount:   "0.001",
					Address:  "test-address",
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newUpbitJSONServer(t, body)
			c := upbit.NewClient("k", "s")
			c.BaseUrl = srv.URL

			res, err := tt.call(context.Background(), c)
			if err == nil {
				t.Fatalf("HTTP 200 error envelope returned nil error (result=%#v)", res)
			}
			var apiErr upbit.ErrorResponse
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T (%v), want upbit.ErrorResponse", err, err)
			}
			if apiErr.ErrorInfo.Name != "insufficient_funds_ask" || apiErr.ErrorInfo.Message != "denied" {
				t.Fatalf("error details = %+v, want name=insufficient_funds_ask message=denied", apiErr.ErrorInfo)
			}
			if !strings.Contains(err.Error(), "insufficient_funds_ask") || !strings.Contains(err.Error(), "denied") {
				t.Fatalf("error text = %q, want exchange name and message", err.Error())
			}
			assertZeroResult(t, res)
		})
	}
}

func TestHTTP200NormalObjectWithErrorText_DecodesSuccessfully(t *testing.T) {
	const orderFields = `"market":"KRW-BTC","uuid":"order-error-1","side":"bid","ord_type":"limit","state":"done","created_at":"2024-01-15T00:00:00"`
	want := upbit.Order{
		Market:    "KRW-BTC",
		Uuid:      "order-error-1",
		Side:      "bid",
		OrdType:   "limit",
		State:     "done",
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
		{"error empty fields", `{"error":{"message":"","name":""},` + orderFields + `}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newUpbitJSONServer(t, tt.body)
			c := upbit.NewClient("k", "s")
			c.BaseUrl = srv.URL

			got, err := c.GetOrder(context.Background(), &upbit.GetOrderRequest{Uuid: "order-uuid"})
			if err != nil {
				t.Fatalf("GetOrder error = %v", err)
			}
			if got == nil || !reflect.DeepEqual(*got, want) {
				t.Fatalf("GetOrder = %+v, want %+v", got, want)
			}
		})
	}
}

func TestHTTP200NormalArrayResponse_DecodesSuccessfully(t *testing.T) {
	const body = `[{"market":"KRW-ERROR","korean_name":"오류","english_name":"error"},{"market":"KRW-BTC","korean_name":"비트코인","english_name":"Bitcoin"}]`

	srv := newUpbitJSONServer(t, body)
	c := upbit.NewClient("k", "s")
	c.BaseUrl = srv.URL

	got, err := c.ListTradingPairs(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTradingPairs error = %v", err)
	}
	want := []upbit.TradingPair{
		{Market: "KRW-ERROR", KoreanName: "오류", EnglishName: "error"},
		{Market: "KRW-BTC", KoreanName: "비트코인", EnglishName: "Bitcoin"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListTradingPairs = %+v, want %+v", got, want)
	}
}
