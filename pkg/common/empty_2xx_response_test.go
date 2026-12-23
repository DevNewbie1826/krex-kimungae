package common_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/bithumb"
	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func newLocalJSONServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if status == http.StatusOK && body == "" {
			w.Header().Set("Content-Length", "0")
		}
		w.WriteHeader(status)
		if body != "" {
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestEmpty2xxResponse(t *testing.T) {
	ctx := context.Background()

	t.Run("empty_200_upbit_GetAccounts", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, "")
		client := upbit.NewClient("k", "s")
		client.BaseUrl = srv.URL

		accounts, err := client.GetAccounts(ctx)
		if err == nil {
			t.Fatalf("GetAccounts() error = nil (accounts=%v); want error for empty 200 body", accounts)
		}
		if !strings.HasPrefix(err.Error(), "JSON 파싱 실패:") {
			t.Fatalf("GetAccounts() error = %q; want JSON 파싱 실패 prefix", err)
		}
	})

	t.Run("empty_200_bithumb_GetAccounts", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, "")
		client := bithumb.NewClient("k", "s")
		client.BaseUrl = srv.URL

		accounts, err := client.GetAccounts(ctx)
		if err == nil {
			t.Fatalf("GetAccounts() error = nil (accounts=%v); want error for empty 200 body", accounts)
		}
		if !strings.HasPrefix(err.Error(), "JSON 파싱 실패:") {
			t.Fatalf("GetAccounts() error = %q; want JSON 파싱 실패 prefix", err)
		}
	})

	t.Run("empty_200_binance_GetAccountInfo", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, "")
		client := binance.NewClient("k", "s", binance.WithBaseURL(srv.URL))

		info, err := client.GetAccountInfo(ctx, nil)
		if err == nil {
			t.Fatalf("GetAccountInfo() error = nil (info=%+v); want error for empty 200 body", info)
		}
		if !strings.HasPrefix(err.Error(), "JSON 파싱 실패:") {
			t.Fatalf("GetAccountInfo() error = %q; want JSON 파싱 실패 prefix", err)
		}
	})

	t.Run("whitespace_only_200_upbit_GetAccounts", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, " \r\n\t")
		client := upbit.NewClient("k", "s")
		client.BaseUrl = srv.URL

		if _, err := client.GetAccounts(ctx); err == nil {
			t.Fatal("GetAccounts() error = nil; want error for whitespace-only 200 body")
		}
	})

	t.Run("no_content_204_stays_success", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusNoContent, "")

		upbitClient := upbit.NewClient("k", "s")
		upbitClient.BaseUrl = srv.URL
		if _, err := upbitClient.GetAccounts(ctx); err != nil {
			t.Fatalf("upbit.GetAccounts() on 204 error = %v; want nil", err)
		}

		bithumbClient := bithumb.NewClient("k", "s")
		bithumbClient.BaseUrl = srv.URL
		if _, err := bithumbClient.GetAccounts(ctx); err != nil {
			t.Fatalf("bithumb.GetAccounts() on 204 error = %v; want nil", err)
		}

		binanceClient := binance.NewClient("k", "s", binance.WithBaseURL(srv.URL))
		if _, err := binanceClient.GetAccountInfo(ctx, nil); err != nil {
			t.Fatalf("binance.GetAccountInfo() on 204 error = %v; want nil", err)
		}
	})

	t.Run("nil_result_empty_200_stays_success", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, "")
		client := common.NewClient(srv.URL, "", "", "", nil, nil)

		if err := client.DoQuery(ctx, http.MethodGet, false, "/v1/accounts", nil, nil); err != nil {
			t.Fatalf("DoQuery(nil result) error = %v; want nil", err)
		}
	})

	t.Run("valid_200_still_decodes", func(t *testing.T) {
		srv := newLocalJSONServer(t, http.StatusOK, `[{"currency":"BTC","balance":"1.5","unit_currency":"KRW"}]`)
		client := upbit.NewClient("k", "s")
		client.BaseUrl = srv.URL

		accounts, err := client.GetAccounts(ctx)
		if err != nil {
			t.Fatalf("GetAccounts() error = %v; want nil", err)
		}
		if len(accounts) != 1 || accounts[0].Currency != "BTC" || accounts[0].Balance != "1.5" {
			t.Fatalf("GetAccounts() = %+v; want one BTC balance of 1.5", accounts)
		}
	})
}
