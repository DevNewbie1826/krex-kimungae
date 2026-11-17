package binance

import (
	"encoding/json"
	"testing"
)

func TestMarketStreamNames(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"aggTrade lowercases symbol", AggTradeStream("BTCUSDT"), "btcusdt@aggTrade"},
		{"trade", TradeStream("ETHUSDT"), "ethusdt@trade"},
		{"kline", KlineStream("BTCUSDT", "1m"), "btcusdt@kline_1m"},
		{"miniTicker", MiniTickerStream("BTCUSDT"), "btcusdt@miniTicker"},
		{"ticker", TickerStream("BTCUSDT"), "btcusdt@ticker"},
		{"bookTicker", BookTickerStream("BTCUSDT"), "btcusdt@bookTicker"},
		{"partial depth 10", PartialDepthStream("BTCUSDT", 10), "btcusdt@depth10"},
		{"diff depth default", DiffDepthStream("BTCUSDT", ""), "btcusdt@depth"},
		{"diff depth 100ms", DiffDepthStream("BTCUSDT", "100ms"), "btcusdt@depth@100ms"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestMarketStreamURL(t *testing.T) {
	tests := []struct {
		name     string
		streams  []string
		combined bool
		want     string
	}{
		{"empty", nil, true, StreamBaseURL},
		{"single combined", []string{"btcusdt@trade"}, true,
			StreamBaseURL + "/stream?streams=btcusdt@trade"},
		{"multiple combined", []string{"btcusdt@trade", "ethusdt@trade"}, true,
			StreamBaseURL + "/stream?streams=btcusdt@trade/ethusdt@trade"},
		{"raw uses first", []string{"btcusdt@trade", "ethusdt@trade"}, false,
			StreamBaseURL + "/ws/btcusdt@trade"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MarketStreamURL(tt.streams, tt.combined); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSubscribePayload_ValidJSON 은 제어 메시지가 유효한 JSON 이고
// 스트림 이름이 왜곡 없이(이중 인코딩 없이) 전달되는지 확인합니다.
func TestSubscribePayload_ValidJSON(t *testing.T) {
	payload, err := SubscribePayload(1, []string{"btcusdt@trade", "btcusdt@depth@100ms"})
	if err != nil {
		t.Fatalf("SubscribePayload: %v", err)
	}

	var got struct {
		Method string   `json:"method"`
		Params []string `json:"params"`
		ID     int      `json:"id"`
	}
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatalf("유효한 JSON 이 아닙니다: %v (%s)", err, payload)
	}

	if got.Method != "SUBSCRIBE" || got.ID != 1 {
		t.Fatalf("method/id = %s/%d", got.Method, got.ID)
	}
	if len(got.Params) != 2 || got.Params[1] != "btcusdt@depth@100ms" {
		t.Fatalf("params = %v", got.Params)
	}
}

func TestUnsubscribePayload_RequiresStreams(t *testing.T) {
	if _, err := UnsubscribePayload(1, nil); err == nil {
		t.Fatal("빈 스트림 목록은 에러여야 합니다")
	}
}

func TestSubscribePayload_StringID(t *testing.T) {
	payload, err := SubscribePayload("req-1", []string{"btcusdt@trade"})
	if err != nil {
		t.Fatalf("SubscribePayload: %v", err)
	}
	if !contains(payload, `"id":"req-1"`) {
		t.Fatalf("문자열 id 가 보존되지 않았습니다: %s", payload)
	}
}

func contains(b []byte, s string) bool {
	return len(s) == 0 || indexOf(string(b), s) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// TestAllMarketTickersStream_UsesDocumentedNames 는 전체 시장 티커 스트림이
// 문서에 있는 !ticker_<window>@arr 형식으로만 만들어지는지 확인합니다.
// 문서에 없는 "!ticker@arr" 는 연결은 되지만 데이터가 오지 않습니다.
func TestAllMarketTickersStream_UsesDocumentedNames(t *testing.T) {
	for _, window := range []string{"1h", "4h", "1d"} {
		t.Run(window, func(t *testing.T) {
			got, err := AllMarketTickersStream(window)
			if err != nil {
				t.Fatalf("AllMarketTickersStream(%q): %v", window, err)
			}
			if want := "!ticker_" + window + "@arr"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}

	for _, bad := range []string{"", "1m", "1H", "24h", "!ticker@arr"} {
		t.Run("reject "+bad, func(t *testing.T) {
			if _, err := AllMarketTickersStream(bad); err == nil {
				t.Fatalf("AllMarketTickersStream(%q) err = nil, want an error", bad)
			}
		})
	}
}
