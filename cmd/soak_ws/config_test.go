package main

import (
	"reflect"
	"testing"
	"time"
)

func clearSoakEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"SOAK_EXCHANGE", "SOAK_URL", "SOAK_MARKETS", "SOAK_DURATION",
		"SOAK_FAULT_MODE", "SOAK_FAULT_INTERVAL", "SOAK_FAULT_DURATION",
		"SOAK_PING_INTERVAL_SEC", "SOAK_PING_TIMEOUT_SEC", "SOAK_LOG_EVERY",
		"SOAK_SUMMARY_FILE", "SOAK_TOXIPROXY_ADDR", "SOAK_TLS_SERVER_NAME",
		"SOAK_TLS_INSECURE_SKIP_VERIFY", "SOAK_PING_TEXT",
		"UPBIT_ACCESS_KEY", "UPBIT_SECRET_KEY", "BITHUMB_ACCESS_KEY",
		"BITHUMB_SECRET_KEY", "LIVE_ORDER_TEST",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, exchange, wantExchange, wantURL string
	}{
		{"unset", "", "upbit", "wss://api.upbit.com/websocket/v1"},
		{"upbit", "  UPBIT  ", "upbit", "wss://api.upbit.com/websocket/v1"},
		{"bithumb", "  BITHUMB  ", "bithumb", "wss://ws-api.bithumb.com/websocket/v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearSoakEnv(t)
			t.Setenv("SOAK_EXCHANGE", tc.exchange)
			t.Setenv("SOAK_SUMMARY_FILE", " summary.json ")
			got, err := loadConfig()
			if err != nil {
				t.Fatal(err)
			}
			want := config{
				Exchange: tc.wantExchange, URL: tc.wantURL,
				Markets: []string{"KRW-BTC", "KRW-ETH"}, Duration: 8 * time.Hour,
				FaultMode: "ping_error", FaultInterval: 5 * time.Minute,
				FaultDuration: 20 * time.Second, PingIntervalSec: 10,
				PingTimeoutSec: 45, LogEvery: 30 * time.Second, SummaryFile: "summary.json",
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("config = %#v; want %#v", got, want)
			}
		})
	}
}

func TestLoadConfigOverrides(t *testing.T) {
	clearSoakEnv(t)
	for key, value := range map[string]string{
		"SOAK_EXCHANGE": " CUSTOM ", "SOAK_URL": " ws://127.0.0.1:1/feed ",
		"SOAK_MARKETS": " KRW-BTC, ,KRW-ETH,KRW-BTC, ", "SOAK_DURATION": " 1ns ",
		"SOAK_FAULT_MODE": " NONE ", "SOAK_FAULT_INTERVAL": " 2ns ",
		"SOAK_FAULT_DURATION": " 1ns ", "SOAK_LOG_EVERY": " 1ns ",
		"SOAK_PING_INTERVAL_SEC": " +1 ", "SOAK_PING_TIMEOUT_SEC": " 1 ",
		"SOAK_SUMMARY_FILE": " result.json ", "SOAK_TOXIPROXY_ADDR": " 127.0.0.1:2 ",
		"SOAK_TLS_SERVER_NAME": " example.invalid ", "SOAK_TLS_INSECURE_SKIP_VERIFY": " TRUE ",
		"SOAK_PING_TEXT": " PING ",
	} {
		t.Setenv(key, value)
	}
	got, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		Exchange: "custom", URL: "ws://127.0.0.1:1/feed",
		Markets: []string{"KRW-BTC", "KRW-ETH", "KRW-BTC"}, Duration: time.Nanosecond,
		FaultMode: "none", FaultInterval: 2 * time.Nanosecond, FaultDuration: time.Nanosecond,
		PingIntervalSec: 1, PingTimeoutSec: 1, LogEvery: time.Nanosecond,
		SummaryFile: "result.json", ToxiproxyAddr: "127.0.0.1:2",
		TLSServerName: "example.invalid", TLSInsecureSkipVerify: true, PingText: "PING",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("config = %#v; want %#v", got, want)
	}
}

func TestLoadConfigMarkets(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      []string
	}{
		{"empty uses default", "", []string{"KRW-BTC", "KRW-ETH"}},
		{"whitespace uses default", " \t ", []string{"KRW-BTC", "KRW-ETH"}},
		{"commas use single fallback", " , , ", []string{"KRW-BTC"}},
		{"case and duplicates preserved", "krw-btc,KRW-BTC,krw-btc", []string{"krw-btc", "KRW-BTC", "krw-btc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearSoakEnv(t)
			t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
			t.Setenv("SOAK_MARKETS", tc.raw)
			cfg, err := loadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.Markets, tc.want) {
				t.Fatalf("markets = %q; want %q", cfg.Markets, tc.want)
			}
		})
	}
}
