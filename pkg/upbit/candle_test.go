package upbit

import (
	"context"
	"net/http"
	"testing"
)

func TestListCandlesDays_PublicGET_QueryParams_Decodes(t *testing.T) {
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `[{"market":"KRW-BTC","candle_date_time_utc":"2023-01-01T00:00:00","candle_date_time_kst":"2023-01-01T09:00:00","opening_price":100.0,"high_price":110.0,"low_price":90.0,"trade_price":105.5,"timestamp":1672531200000,"candle_acc_trade_price":1000000.0,"candle_acc_trade_volume":10000.0,"prev_closing_price":99.0,"change_price":6.5,"change_rate":0.06565656565656566,"converted_trade_price":105000.0}]`), nil
	})

	candles, err := c.ListCandlesDays(context.Background(), &ListCandlesDaysRequest{
		Market:              "KRW-BTC",
		Count:               2,
		ConvertingPriceUnit: "KRW",
	})
	if err != nil {
		t.Fatalf("ListCandlesDays returned error: %v", err)
	}
	if len(candles) != 1 {
		t.Fatalf("expected 1 candle, got %d", len(candles))
	}
	if candles[0].Market != "KRW-BTC" || candles[0].TradePrice != 105.5 || candles[0].Timestamp != 1672531200000 {
		t.Fatalf("decoded candle mismatch: %+v", candles[0])
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodGet {
		t.Fatalf("method mismatch: got=%s", captured.Method)
	}
	if captured.URL.Path != "/v1/candles/days" {
		t.Fatalf("path mismatch: got=%s", captured.URL.Path)
	}
	if captured.Header.Get("Accept") != "application/json" {
		t.Fatalf("accept mismatch: got=%q", captured.Header.Get("Accept"))
	}
	q := captured.URL.Query()
	if q.Get("market") != "KRW-BTC" || q.Get("count") != "2" || q.Get("converting_price_unit") != "KRW" {
		t.Fatalf("query params mismatch: got=%v", q)
	}
	if captured.Header.Get("Authorization") != "" {
		t.Fatal("public request must not carry Authorization header")
	}
}
