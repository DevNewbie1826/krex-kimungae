package bithumb

import (
	"context"
	"net/http"
	"testing"
)

func TestListMarketCodes_PublicGET_Decodes(t *testing.T) {
	var gotPath, gotMethod string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotMethod = req.Method
		return newResponse(http.StatusOK, `[
			{"market":"KRW-BTC","korean_name":"비트코인","english_name":"Bitcoin","market_warning":"NONE","is_trading_suspended":false},
			{"market":"KRW-ETH","korean_name":"이더리움","english_name":"Ethereum","market_warning":"NONE","is_trading_suspended":false}
		]`), nil
	})

	resp, err := client.ListMarketCodes(context.Background(), true)
	if err != nil {
		t.Fatalf("ListMarketCodes returned error: %v", err)
	}
	if gotPath != "/v1/market/all" {
		t.Errorf("path mismatch: got=%q", gotPath)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method mismatch: got=%q", gotMethod)
	}
	if len(resp) != 2 {
		t.Fatalf("decoded %d markets, want 2", len(resp))
	}
	if resp[0].Market != "KRW-BTC" || resp[0].KoreanName != "비트코인" || resp[0].EnglishName != "Bitcoin" {
		t.Errorf("decoded market mismatch: %+v", resp[0])
	}
	if resp[0].IsTradingSuspended || resp[0].MarketWarning != "NONE" {
		t.Errorf("decoded flags mismatch: %+v", resp[0])
	}
}

// 4. A-3/A-5 모델 수정: RecentTradesHistory의 분수 change_price + 큰 int64 timestamp/sequential_id
func TestRecentTradesHistory_ModelFix_DecodesFractionalAndInt64(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[
			{
				"market": "KRW-BTC",
				"trade_date_utc": "2024-01-15",
				"trade_time_utc": "10:30:00",
				"timestamp": 1705314600000,
				"trade_price": 52445000.5,
				"trade_volume": 0.0123,
				"prev_closing_price": 52000000.25,
				"change_price": 445000.75,
				"ask_bid": "ASK",
				"sequential_id": 1698375298475321
			}
		]`), nil
	})

	resp, err := client.RecentTradesHistory(context.Background(), RecentTradesHistoryRequest{
		Market: "KRW-BTC",
		Count:  1,
	})
	if err != nil {
		t.Fatalf("RecentTradesHistory returned error: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("decoded %d ticks, want 1", len(resp))
	}
	// ChangePrice(ChanePrice 오타 수정)가 분수값을 그대로 디코딩해야 합니다.
	if resp[0].ChangePrice != 445000.75 {
		t.Errorf("ChangePrice mismatch: got=%v want=445000.75", resp[0].ChangePrice)
	}
	if resp[0].TradePrice != 52445000.5 {
		t.Errorf("TradePrice mismatch: got=%v want=52445000.5", resp[0].TradePrice)
	}
	// 큰 값이 int64에 정확히 들어맞아야 합니다.
	if resp[0].Timestamp != int64(1705314600000) {
		t.Errorf("Timestamp mismatch: got=%d want=1705314600000", resp[0].Timestamp)
	}
	if resp[0].SequentialID != int64(1698375298475321) {
		t.Errorf("SequentialID mismatch: got=%d want=1698375298475321", resp[0].SequentialID)
	}
}
