package bithumb_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

func newPublicMarketTestClient(t *testing.T, handler http.HandlerFunc) *bithumb.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := bithumb.NewClient("test-api-key", "test-secret-key")
	client.BaseUrl = server.URL
	return client
}

func TestBithumbMarketDecimalPriceDecoding(t *testing.T) {
	t.Run("ticker decimal prices", func(t *testing.T) {
		client := newPublicMarketTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/ticker" {
				http.NotFound(w, r)
				return
			}
			if got := r.URL.Query().Get("markets"); got != "KRW-SHIB,KRW-DOGE" {
				http.Error(w, "unexpected markets: "+got, http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[
				{"market":"KRW-SHIB","trade_date":"2026-12-24","trade_time":"10:30:00","trade_date_kst":"2026-12-24","trade_time_kst":"19:30:00","trade_timestamp":1794364976,"opening_price":0.0043,"high_price":0.0045,"low_price":0.0041,"trade_price":0.0044,"prev_closing_price":0.0042,"change":"RISE","change_price":0.0002,"change_rate":0.0476190476,"signed_change_price":0.0002,"signed_change_rate":0.0476190476,"trade_volume":12345.6789,"acc_trade_price":987654321.5,"acc_trade_price_24h":1234567890.25,"acc_trade_volume":1000000.5,"acc_trade_volume_24h":2000000.75,"highest_52_week_price":0.0125,"highest_52_week_date":"2026-01-02","lowest_52_week_price":0.0031,"lowest_52_week_date":"2026-11-15","timestamp":1794364976},
				{"market":"KRW-DOGE","opening_price":50000000.5,"high_price":51000000.25,"low_price":49000000.75,"trade_price":50500000.5,"prev_closing_price":50000000.0,"change_price":500000.5,"signed_change_price":500000.5,"highest_52_week_price":75000000.5,"lowest_52_week_price":10000000.25}
			]`)
		})

		resp, err := client.CurrentPriceInformation(context.Background(), "KRW-SHIB,KRW-DOGE")
		if err != nil {
			t.Fatalf("CurrentPriceInformation returned error: %v", err)
		}
		if len(resp) != 2 {
			t.Fatalf("decoded %d tickers, want 2", len(resp))
		}

		shib := resp[0]
		if shib.Market != "KRW-SHIB" || shib.TradeDate != "2026-12-24" || shib.TradeTime != "10:30:00" ||
			shib.TradeDateKst != "2026-12-24" || shib.TradeTimeKst != "19:30:00" {
			t.Errorf("non-price ticker fields mismatch: %+v", shib)
		}
		if shib.TradeTimestamp != 1794364976 || shib.Timestamp != 1794364976 {
			t.Errorf("timestamps mismatch: trade=%d timestamp=%d", shib.TradeTimestamp, shib.Timestamp)
		}
		if shib.Change != "RISE" || shib.ChangeRate != 0.0476190476 || shib.SignedChangeRate != 0.0476190476 {
			t.Errorf("change fields mismatch: change=%q change_rate=%v signed_change_rate=%v", shib.Change, shib.ChangeRate, shib.SignedChangeRate)
		}
		if shib.TradeVolume != 12345.6789 || shib.AccTradePrice != 987654321.5 ||
			shib.AccTradePrice24h != 1234567890.25 || shib.AccTradeVolume != 1000000.5 || shib.AccTradeVolume24h != 2000000.75 {
			t.Errorf("volume/value fields mismatch: %+v", shib)
		}
		if shib.Highest52WeekDate != "2026-01-02" || shib.Lowest52WeekDate != "2026-11-15" {
			t.Errorf("52-week dates mismatch: high=%q low=%q", shib.Highest52WeekDate, shib.Lowest52WeekDate)
		}

		for _, tc := range []struct {
			name string
			got  float64
			want float64
		}{
			{"KRW-SHIB opening_price", float64(shib.OpeningPrice), 0.0043},
			{"KRW-SHIB high_price", float64(shib.HighPrice), 0.0045},
			{"KRW-SHIB low_price", float64(shib.LowPrice), 0.0041},
			{"KRW-SHIB trade_price", float64(shib.TradePrice), 0.0044},
			{"KRW-SHIB prev_closing_price", float64(shib.PrevClosingPrice), 0.0042},
			{"KRW-SHIB change_price", float64(shib.ChangePrice), 0.0002},
			{"KRW-SHIB signed_change_price", float64(shib.SignedChangePrice), 0.0002},
			{"KRW-SHIB highest_52_week_price", float64(shib.Highest52WeekPrice), 0.0125},
			{"KRW-SHIB lowest_52_week_price", float64(shib.Lowest52WeekPrice), 0.0031},
			{"KRW-DOGE opening_price", float64(resp[1].OpeningPrice), 50000000.5},
			{"KRW-DOGE high_price", float64(resp[1].HighPrice), 51000000.25},
			{"KRW-DOGE low_price", float64(resp[1].LowPrice), 49000000.75},
			{"KRW-DOGE trade_price", float64(resp[1].TradePrice), 50500000.5},
			{"KRW-DOGE prev_closing_price", float64(resp[1].PrevClosingPrice), 50000000.0},
			{"KRW-DOGE change_price", float64(resp[1].ChangePrice), 500000.5},
			{"KRW-DOGE signed_change_price", float64(resp[1].SignedChangePrice), 500000.5},
			{"KRW-DOGE highest_52_week_price", float64(resp[1].Highest52WeekPrice), 75000000.5},
			{"KRW-DOGE lowest_52_week_price", float64(resp[1].Lowest52WeekPrice), 10000000.25},
		} {
			if tc.got != tc.want {
				t.Errorf("%s mismatch: got=%v want=%v", tc.name, tc.got, tc.want)
			}
		}
	})

	t.Run("ticker integer prices", func(t *testing.T) {
		client := newPublicMarketTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/ticker" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[
				{"market":"KRW-BTC","trade_timestamp":1794364976,"opening_price":50000000,"high_price":51000000,"low_price":49000000,"trade_price":50500000,"prev_closing_price":50000000,"change":"RISE","change_price":500000,"signed_change_price":500000,"highest_52_week_price":75000000,"lowest_52_week_price":10000000,"timestamp":1794364976}
			]`)
		})

		resp, err := client.CurrentPriceInformation(context.Background(), "KRW-BTC")
		if err != nil {
			t.Fatalf("CurrentPriceInformation returned error: %v", err)
		}
		if len(resp) != 1 {
			t.Fatalf("decoded %d tickers, want 1", len(resp))
		}
		btc := resp[0]
		if btc.Market != "KRW-BTC" || btc.Change != "RISE" || btc.TradeTimestamp != 1794364976 || btc.Timestamp != 1794364976 {
			t.Errorf("non-price fields mismatch: %+v", btc)
		}
		for _, tc := range []struct {
			name string
			got  float64
			want float64
		}{
			{"opening_price", float64(btc.OpeningPrice), 50000000.0},
			{"high_price", float64(btc.HighPrice), 51000000.0},
			{"low_price", float64(btc.LowPrice), 49000000.0},
			{"trade_price", float64(btc.TradePrice), 50500000.0},
			{"prev_closing_price", float64(btc.PrevClosingPrice), 50000000.0},
			{"change_price", float64(btc.ChangePrice), 500000.0},
			{"signed_change_price", float64(btc.SignedChangePrice), 500000.0},
			{"highest_52_week_price", float64(btc.Highest52WeekPrice), 75000000.0},
			{"lowest_52_week_price", float64(btc.Lowest52WeekPrice), 10000000.0},
		} {
			if tc.got != tc.want {
				t.Errorf("%s mismatch: got=%v want=%v", tc.name, tc.got, tc.want)
			}
		}
	})

	t.Run("orderbook decimal prices", func(t *testing.T) {
		client := newPublicMarketTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/orderbook" {
				http.NotFound(w, r)
				return
			}
			if got := r.URL.Query().Get("markets"); got != "KRW-SHIB" {
				http.Error(w, "unexpected markets: "+got, http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[
				{"market":"KRW-SHIB","timestamp":1794364976,"total_ask_size":1234.5,"total_bid_size":2345.75,"orderbook_units":[
					{"ask_price":50000000.5,"bid_price":49999999.25,"ask_size":10.5,"bid_size":20.25},
					{"ask_price":0.0044,"bid_price":0.0043,"ask_size":100.0,"bid_size":200.0}
				]}
			]`)
		})

		resp, err := client.GetOrderbookInformation(context.Background(), "KRW-SHIB")
		if err != nil {
			t.Fatalf("GetOrderbookInformation returned error: %v", err)
		}
		if len(resp) != 1 {
			t.Fatalf("decoded %d orderbooks, want 1", len(resp))
		}
		ob := resp[0]
		if ob.Market != "KRW-SHIB" || ob.Timestamp != 1794364976 || ob.TotalAskSize != 1234.5 || ob.TotalBidSize != 2345.75 {
			t.Errorf("orderbook fields mismatch: %+v", ob)
		}
		if len(ob.OrderbookUnits) != 2 {
			t.Fatalf("decoded %d orderbook units, want 2", len(ob.OrderbookUnits))
		}
		units := ob.OrderbookUnits
		if float64(units[0].AskPrice) != 50000000.5 || float64(units[0].BidPrice) != 49999999.25 ||
			units[0].AskSize != 10.5 || units[0].BidSize != 20.25 {
			t.Errorf("first orderbook unit mismatch: %+v", units[0])
		}
		if float64(units[1].AskPrice) != 0.0044 || float64(units[1].BidPrice) != 0.0043 ||
			units[1].AskSize != 100.0 || units[1].BidSize != 200.0 {
			t.Errorf("second orderbook unit mismatch: %+v", units[1])
		}
	})
}
