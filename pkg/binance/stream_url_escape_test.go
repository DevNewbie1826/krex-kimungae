package binance_test

import (
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func TestMarketStreamURL_PreservesASCII(t *testing.T) {
	tests := []struct {
		name     string
		streams  []string
		combined bool
		want     string
	}{
		{
			name:     "combined ascii",
			streams:  []string{"btcusdt@trade", "ethusdt@trade"},
			combined: true,
			want:     binance.StreamBaseURL + "/stream?streams=btcusdt@trade/ethusdt@trade",
		},
		{
			name:     "raw ascii uses first",
			streams:  []string{"btcusdt@trade", "ethusdt@trade"},
			combined: false,
			want:     binance.StreamBaseURL + "/ws/btcusdt@trade",
		},
		{
			name:     "combined all-market stream keeps bang",
			streams:  []string{binance.AllMarketMiniTickersStream, "btcusdt@trade"},
			combined: true,
			want:     binance.StreamBaseURL + "/stream?streams=!miniTicker@arr/btcusdt@trade",
		},
		{
			name:     "raw all-market ticker keeps bang",
			streams:  []string{"!ticker_1h@arr"},
			combined: false,
			want:     binance.StreamBaseURL + "/ws/!ticker_1h@arr",
		},
		{
			name:     "ascii punctuation preserved",
			streams:  []string{"btc-usdt_1.2:x@trade"},
			combined: true,
			want:     binance.StreamBaseURL + "/stream?streams=btc-usdt_1.2:x@trade",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := binance.MarketStreamURL(tt.streams, tt.combined); got != tt.want {
				t.Fatalf("MarketStreamURL(%q, %v) = %q, want %q", tt.streams, tt.combined, got, tt.want)
			}
		})
	}
}

func TestMarketStreamURL_EscapesNonASCII(t *testing.T) {
	const encoded = "%E5%B8%81%E5%AE%89%E4%BA%BA%E7%94%9Fusdt@trade"

	tests := []struct {
		name     string
		streams  []string
		combined bool
		want     string
	}{
		{
			name:     "combined non-ascii and ascii",
			streams:  []string{"币安人生usdt@trade", "btcusdt@trade"},
			combined: true,
			want:     binance.StreamBaseURL + "/stream?streams=" + encoded + "/btcusdt@trade",
		},
		{
			name:     "combined non-ascii second",
			streams:  []string{"btcusdt@trade", "币安人生usdt@trade"},
			combined: true,
			want:     binance.StreamBaseURL + "/stream?streams=btcusdt@trade/" + encoded,
		},
		{
			name:     "raw non-ascii uses first",
			streams:  []string{"币安人生usdt@trade", "btcusdt@trade"},
			combined: false,
			want:     binance.StreamBaseURL + "/ws/" + encoded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := binance.MarketStreamURL(tt.streams, tt.combined); got != tt.want {
				t.Fatalf("MarketStreamURL(%q, %v) = %q, want %q", tt.streams, tt.combined, got, tt.want)
			}
		})
	}
}

func TestMarketStreamURLWithBase_EscapesNonASCIIAndKeepsASCII(t *testing.T) {
	const base = "wss://example.test"
	const encoded = "%E5%B8%81%E5%AE%89%E4%BA%BA%E7%94%9Fusdt@trade"

	tests := []struct {
		name     string
		baseURL  string
		streams  []string
		combined bool
		want     string
	}{
		{
			name:     "combined non-ascii trims trailing slash",
			baseURL:  base + "/",
			streams:  []string{"币安人生usdt@trade", "btcusdt@trade"},
			combined: true,
			want:     base + "/stream?streams=" + encoded + "/btcusdt@trade",
		},
		{
			name:     "raw non-ascii",
			baseURL:  base,
			streams:  []string{"币安人生usdt@trade", "btcusdt@trade"},
			combined: false,
			want:     base + "/ws/" + encoded,
		},
		{
			name:     "raw ascii unchanged",
			baseURL:  base + "/",
			streams:  []string{"btcusdt@trade"},
			combined: false,
			want:     base + "/ws/btcusdt@trade",
		},
		{
			name:     "empty streams returns trimmed base",
			baseURL:  base + "///",
			streams:  nil,
			combined: true,
			want:     base,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := binance.MarketStreamURLWithBase(tt.baseURL, tt.streams, tt.combined); got != tt.want {
				t.Fatalf("MarketStreamURLWithBase(%q, %q, %v) = %q, want %q", tt.baseURL, tt.streams, tt.combined, got, tt.want)
			}
		})
	}
}
