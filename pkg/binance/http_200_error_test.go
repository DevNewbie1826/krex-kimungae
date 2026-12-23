package binance_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func newBinanceJSONServer(t *testing.T, body string) *httptest.Server {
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

func TestHTTP200SystemStatusWithErrorText_DecodesSuccessfully(t *testing.T) {
	tests := []struct {
		name string
		body string
		want binance.SystemStatus
	}{
		{"msg no error", `{"status":0,"msg":"no error"}`, binance.SystemStatus{Status: 0, Msg: "no error"}},
		{"msg error", `{"status":0,"msg":"error"}`, binance.SystemStatus{Status: 0, Msg: "error"}},
		{"maintenance error text", `{"status":1,"msg":"error detected"}`, binance.SystemStatus{Status: 1, Msg: "error detected"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newBinanceJSONServer(t, tt.body)
			c := binance.NewClient("k", "s", binance.WithBaseURL(srv.URL))

			got, err := c.GetServiceStatus(context.Background())
			if err != nil {
				t.Fatalf("GetServiceStatus error = %v", err)
			}
			if got == nil || *got != tt.want {
				t.Fatalf("GetServiceStatus = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHTTP200SystemStatusWithNonEnvelopeErrorField_DecodesSuccessfully(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"error null", `{"error":null,"status":1,"msg":"ok"}`},
		{"error string", `{"error":"none","status":1,"msg":"ok"}`},
		{"error array", `{"error":[],"status":1,"msg":"ok"}`},
		{"error empty object", `{"error":{},"status":1,"msg":"ok"}`},
		{"error non-envelope object", `{"error":{"foo":"bar"},"status":1,"msg":"ok"}`},
		{"error empty name", `{"error":{"name":""},"status":1,"msg":"ok"}`},
		{"error non-string name", `{"error":{"name":123},"status":1,"msg":"ok"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newBinanceJSONServer(t, tt.body)
			c := binance.NewClient("k", "s", binance.WithBaseURL(srv.URL))

			got, err := c.GetServiceStatus(context.Background())
			if err != nil {
				t.Fatalf("GetServiceStatus error = %v", err)
			}
			want := binance.SystemStatus{Status: 1, Msg: "ok"}
			if got == nil || *got != want {
				t.Fatalf("GetServiceStatus = %+v, want %+v", got, want)
			}
		})
	}
}

func TestHTTP200SymbolsWithErrorText_DecodeSuccessfully(t *testing.T) {
	const body = `[{"symbol":"ERRORUSDT","price":"1.23"},{"symbol":"errorUSDT","price":"4.56"},{"symbol":"BTCUSDT","price":"50000.10"}]`

	srv := newBinanceJSONServer(t, body)
	c := binance.NewClient("k", "s", binance.WithBaseURL(srv.URL))

	got, err := c.ListPrices(context.Background(), &binance.ListTickersRequest{})
	if err != nil {
		t.Fatalf("ListPrices error = %v", err)
	}
	want := []binance.PriceTicker{
		{Symbol: "ERRORUSDT", Price: "1.23"},
		{Symbol: "errorUSDT", Price: "4.56"},
		{Symbol: "BTCUSDT", Price: "50000.10"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListPrices = %+v, want %+v", got, want)
	}
}
