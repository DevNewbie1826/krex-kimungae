package bithumb_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

func TestGetDepositWithdrawFee_V2PathAndRateFields(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		currency string
		body     string
		wantNet  map[string]any
	}{
		{
			name:     "rate-based fee with min and max",
			currency: "BTC",
			body:     `[{"name":"비트코인","currency":"BTC","networks":[{"net_name":"BTC","deposit_fee_quantity":"0","deposit_minimum_quantity":"0.0001","withdraw_fee_quantity":"0.0005","withdraw_minimum_quantity":"0.001","withdraw_rate":"0.01","withdraw_fee_min":"1","withdraw_fee_max":"100"}]}]`,
			wantNet: map[string]any{
				"net_name":                  "BTC",
				"deposit_fee_quantity":      "0",
				"deposit_minimum_quantity":  "0.0001",
				"withdraw_fee_quantity":     "0.0005",
				"withdraw_minimum_quantity": "0.001",
				"withdraw_rate":             "0.01",
				"withdraw_fee_min":          "1",
				"withdraw_fee_max":          "100",
			},
		},
		{
			name:     "null rate fields decode safely",
			currency: "ETH",
			body:     `[{"name":"이더리움","currency":"ETH","networks":[{"net_name":"ETH","deposit_fee_quantity":"0","deposit_minimum_quantity":"0.01","withdraw_fee_quantity":"0.0005","withdraw_minimum_quantity":"0.01","withdraw_rate":null,"withdraw_fee_min":null,"withdraw_fee_max":null}]}]`,
			wantNet: map[string]any{
				"net_name":                  "ETH",
				"deposit_fee_quantity":      "0",
				"deposit_minimum_quantity":  "0.01",
				"withdraw_fee_quantity":     "0.0005",
				"withdraw_minimum_quantity": "0.01",
				"withdraw_rate":             "",
				"withdraw_fee_min":          "",
				"withdraw_fee_max":          "",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath, gotQuery string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			client := bithumb.NewClient("test-api-key", "test-secret-key")
			client.BaseUrl = server.URL

			got, err := client.GetDepositWithdrawFee(ctx, tc.currency)
			if err != nil {
				t.Fatalf("GetDepositWithdrawFee(%q) error: %v", tc.currency, err)
			}

			wantPath := "/v2/fee/inout/" + tc.currency
			if gotMethod != http.MethodGet || gotPath != wantPath || gotQuery != "" {
				t.Errorf("request = %s %s?%s, want GET %s", gotMethod, gotPath, gotQuery, wantPath)
			}

			// Marshal through the public JSON contract so this test compiles on both
			// the pre-fix tree (fields dropped) and the fixed tree.
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("marshal response: %v", err)
			}
			var decoded []struct {
				Currency string           `json:"currency"`
				Networks []map[string]any `json:"networks"`
			}
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if len(decoded) != 1 || len(decoded[0].Networks) != 1 {
				t.Fatalf("decoded = %#v, want one asset with one network", decoded)
			}
			if decoded[0].Currency != tc.currency {
				t.Errorf("currency = %q, want %q", decoded[0].Currency, tc.currency)
			}
			gotNet := decoded[0].Networks[0]
			for field, want := range tc.wantNet {
				value, ok := gotNet[field]
				if !ok || value != want {
					t.Errorf("network[%q] = %v (present=%t), want %q", field, value, ok, want)
				}
			}
		})
	}
}
