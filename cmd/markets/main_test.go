package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	upbitPairsJSON = `[
		{"market":"KRW-BTC"},
		{"market":"USDT-BTC"},
		{"market":"KRW-ETH"}
	]`

	binanceExchangeInfoJSON = `{
		"symbols": [
			{"symbol":"BTCUSDT","contractType":"PERPETUAL","status":"TRADING","baseAsset":"BTC","quoteAsset":"USDT"},
			{"symbol":"ETHUSDT","contractType":"PERPETUAL","status":"TRADING","baseAsset":"ETH","quoteAsset":"USDT"}
		]
	}`
)

func newJSONServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setBaseURLs(t *testing.T, upbitURL, binanceURL string) {
	t.Helper()

	prevUpbit, prevBinance := upbitBaseURL, binanceBaseURL
	upbitBaseURL, binanceBaseURL = upbitURL, binanceURL
	t.Cleanup(func() {
		upbitBaseURL, binanceBaseURL = prevUpbit, prevBinance
	})
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func captureLog(t *testing.T, fn func()) string {
	t.Helper()

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	fn()
	return buf.String()
}

func TestRefreshReturnsErrorOnLookupFailure(t *testing.T) {
	tests := []struct {
		name          string
		upbitStatus   int
		upbitBody     string
		binanceStatus int
		binanceBody   string
		wantErr       string
	}{
		{
			name:          "upbit 5xx",
			upbitStatus:   http.StatusInternalServerError,
			upbitBody:     `{"error":{"message":"internal error","name":"INTERNAL_ERROR"}}`,
			binanceStatus: http.StatusOK,
			binanceBody:   binanceExchangeInfoJSON,
			wantErr:       "업비트 마켓 조회 실패",
		},
		{
			name:          "upbit schema error",
			upbitStatus:   http.StatusOK,
			upbitBody:     `not-json`,
			binanceStatus: http.StatusOK,
			binanceBody:   binanceExchangeInfoJSON,
			wantErr:       "업비트 마켓 조회 실패",
		},
		{
			name:          "binance 5xx",
			upbitStatus:   http.StatusOK,
			upbitBody:     upbitPairsJSON,
			binanceStatus: http.StatusInternalServerError,
			binanceBody:   `{"code":-1000,"msg":"internal error"}`,
			wantErr:       "바이낸스 선물 마켓 조회 실패",
		},
		{
			name:          "binance schema error",
			upbitStatus:   http.StatusOK,
			upbitBody:     upbitPairsJSON,
			binanceStatus: http.StatusOK,
			binanceBody:   `not-json`,
			wantErr:       "바이낸스 선물 마켓 조회 실패",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			upbitSrv := newJSONServer(t, tc.upbitStatus, tc.upbitBody)
			binanceSrv := newJSONServer(t, tc.binanceStatus, tc.binanceBody)
			setBaseURLs(t, upbitSrv.URL, binanceSrv.URL)

			var err error
			out := captureStdout(t, func() {
				err = refresh(context.Background(), 0)
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("refresh error = %v; want error containing %q", err, tc.wantErr)
			}
			if out != "" {
				t.Fatalf("stdout = %q; want empty on lookup failure", out)
			}
		})
	}
}

func TestRunOneShotReturnsErrorOnFailure(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		t.Run(interval.String(), func(t *testing.T) {
			var upbitRequests atomic.Int64
			upbitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				upbitRequests.Add(1)
				http.Error(w, "upstream failure", http.StatusBadGateway)
			}))
			t.Cleanup(upbitSrv.Close)
			binanceSrv := newJSONServer(t, http.StatusOK, binanceExchangeInfoJSON)
			setBaseURLs(t, upbitSrv.URL, binanceSrv.URL)

			var err error
			out := captureStdout(t, func() {
				err = run(context.Background(), interval)
			})
			if err == nil || !strings.Contains(err.Error(), "업비트 마켓 조회 실패") {
				t.Fatalf("run error = %v; want upbit lookup failure", err)
			}
			if got := upbitRequests.Load(); got != 1 {
				t.Fatalf("upbit requests = %d; want 1 in one-shot mode", got)
			}
			if out != "" {
				t.Fatalf("stdout = %q; want empty on lookup failure", out)
			}
		})
	}
}

func TestRunOneShotSuccessPrintsResult(t *testing.T) {
	upbitSrv := newJSONServer(t, http.StatusOK, upbitPairsJSON)
	binanceSrv := newJSONServer(t, http.StatusOK, binanceExchangeInfoJSON)
	setBaseURLs(t, upbitSrv.URL, binanceSrv.URL)

	var err error
	out := captureStdout(t, func() {
		err = run(context.Background(), 0)
	})
	if err != nil {
		t.Fatalf("run error = %v; want nil", err)
	}
	for _, want := range []string{
		"] 업비트 페어: 3개 (기초자산 2개)\n",
		"바이낸스 USDⓈ-M 무기한(거래 중): 2개\n",
		"공동상장 기초자산: 2개\n",
		"  BTC        BTCUSDT        KRW-BTC\n",
		"  ETH        ETHUSDT        KRW-ETH\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout = %q; want substring %q", out, want)
		}
	}
}

func TestRunRepeatedContinuesAfterLookupFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var upbitRequests atomic.Int64
	upbitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if upbitRequests.Add(1) >= 2 {
			cancel()
		}
		http.Error(w, "upstream failure", http.StatusBadGateway)
	}))
	t.Cleanup(upbitSrv.Close)
	binanceSrv := newJSONServer(t, http.StatusOK, binanceExchangeInfoJSON)
	setBaseURLs(t, upbitSrv.URL, binanceSrv.URL)

	var err error
	logs := captureLog(t, func() {
		err = run(ctx, 5*time.Millisecond)
	})
	if err != nil {
		t.Fatalf("run error = %v; want nil after context cancellation", err)
	}
	if got := upbitRequests.Load(); got < 2 {
		t.Fatalf("upbit requests = %d; want at least 2 (repeated mode must continue after failure)", got)
	}
	if got := strings.Count(logs, "업비트 마켓 조회 실패"); got < 2 {
		t.Fatalf("logged failures = %d in %q; want at least 2", got, logs)
	}
}
