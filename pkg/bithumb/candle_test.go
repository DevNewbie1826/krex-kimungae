package bithumb

import (
	"context"
	"net/http"
	"testing"
)

// 5. A-6/A-7 모델 수정: DailyCandles의 분수 trade_price + converted_trade_price
func TestDailyCandles_ModelFix_DecodesFractionalAndConvertedPrice(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[
			{
				"market": "KRW-BTC",
				"candle_date_time_utc": "2024-01-15T00:00:00",
				"candle_date_time_kst": "2024-01-15T09:00:00",
				"opening_price": 52000000.5,
				"high_price": 52500000.25,
				"low_price": 51800000.75,
				"trade_price": 52445000.5,
				"timestamp": 1705287600000,
				"candle_acc_trade_price": 123456789.5,
				"candle_acc_trade_volume": 2.3456,
				"prev_closing_price": 52000000.0,
				"change_price": 445000.5,
				"change_rate": 0.00856,
				"converted_trade_price": 52445000.5
			}
		]`), nil
	})

	resp, err := client.DailyCandles(context.Background(), DailyCandlesRequest{
		Market:              "KRW-BTC",
		Count:               1,
		ConvertingPriceUnit: "KRW",
	})
	if err != nil {
		t.Fatalf("DailyCandles returned error: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("decoded %d candles, want 1", len(resp))
	}
	if resp[0].TradePrice != 52445000.5 {
		t.Errorf("TradePrice mismatch: got=%v want=52445000.5", resp[0].TradePrice)
	}
	if resp[0].ConvertedTradePrice != 52445000.5 {
		t.Errorf("ConvertedTradePrice mismatch: got=%v want=52445000.5", resp[0].ConvertedTradePrice)
	}
	if resp[0].OpeningPrice != 52000000.5 || resp[0].HighPrice != 52500000.25 || resp[0].LowPrice != 51800000.75 {
		t.Errorf("price fields mismatch: %+v", resp[0])
	}
	if resp[0].Timestamp != int64(1705287600000) {
		t.Errorf("Timestamp mismatch: got=%d want=1705287600000", resp[0].Timestamp)
	}
}
