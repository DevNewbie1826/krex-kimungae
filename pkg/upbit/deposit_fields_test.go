package upbit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func newJSONTestClient(t *testing.T, body string) *upbit.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	c := upbit.NewClient("test-access-key", "test-secret-key")
	c.BaseUrl = srv.URL
	return c
}

func marshalJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal returned error: %v", err)
	}
	return string(b)
}

// ListDeposits must retain state_reason and required_action in decoded results.
func TestListDeposits_StateReasonAndRequiredAction_Retained(t *testing.T) {
	c := newJSONTestClient(t, `[{"type":"deposit","uuid":"u","currency":"BTC","net_type":"BTC","txid":"t","state":"SCREENING","state_reason":"travel_rule","required_action":"submit_travel_rule","created_at":"2027-01-14T10:00:00+09:00","done_at":null,"amount":"1","fee":"0","transaction_type":"default"}]`)

	deposits, err := c.ListDeposits(context.Background(), &upbit.ListDepositsRequest{})
	if err != nil {
		t.Fatalf("ListDeposits returned error: %v", err)
	}
	if len(deposits) != 1 {
		t.Fatalf("len(deposits) = %d, want 1", len(deposits))
	}

	got := marshalJSON(t, deposits)
	for _, want := range []string{
		`"state":"SCREENING"`,
		`"state_reason":"travel_rule"`,
		`"required_action":"submit_travel_rule"`,
		`"amount":"1"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("decoded deposits JSON missing %s: %s", want, got)
		}
	}
}

// GetDeposit must retain state_reason and required_action in its decoded result.
func TestGetDeposit_StateReasonAndRequiredAction_Retained(t *testing.T) {
	c := newJSONTestClient(t, `{"type":"deposit","uuid":"u","currency":"BTC","net_type":"BTC","txid":"t","state":"SCREENING","state_reason":"travel_rule","required_action":"submit_travel_rule","created_at":"2027-01-14T10:00:00+09:00","done_at":null,"amount":"1","fee":"0","transaction_type":"default"}`)

	resp, err := c.GetDeposit(context.Background(), &upbit.GetDepositRequest{})
	if err != nil {
		t.Fatalf("GetDeposit returned error: %v", err)
	}

	got := marshalJSON(t, resp)
	for _, want := range []string{
		`"state":"SCREENING"`,
		`"state_reason":"travel_rule"`,
		`"required_action":"submit_travel_rule"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("decoded deposit JSON missing %s: %s", want, got)
		}
	}
}

// Null, empty, and absent state_reason/required_action values must round-trip
// as JSON null, "", and null respectively while existing fields stay intact.
func TestListDeposits_StateReasonAndRequiredAction_NullEmptyAndAbsent(t *testing.T) {
	tests := []struct {
		name  string
		extra string
		want  []string
	}{
		{
			name:  "null values",
			extra: `,"state_reason":null,"required_action":null`,
			want:  []string{`"state_reason":null`, `"required_action":null`},
		},
		{
			name:  "empty strings",
			extra: `,"state_reason":"","required_action":""`,
			want:  []string{`"state_reason":""`, `"required_action":""`},
		},
		{
			name:  "absent fields",
			extra: "",
			want:  []string{`"state_reason":null`, `"required_action":null`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fmt.Sprintf(`[{"type":"deposit","uuid":"u","currency":"BTC","net_type":"BTC","txid":"t","state":"ACCEPTED"%s,"created_at":"2027-01-14T10:00:00+09:00","done_at":null,"amount":"1","fee":"0","transaction_type":"default"}]`, tt.extra)
			c := newJSONTestClient(t, body)

			deposits, err := c.ListDeposits(context.Background(), &upbit.ListDepositsRequest{})
			if err != nil {
				t.Fatalf("ListDeposits returned error: %v", err)
			}
			if len(deposits) != 1 {
				t.Fatalf("len(deposits) = %d, want 1", len(deposits))
			}

			got := marshalJSON(t, deposits)
			want := append([]string{`"uuid":"u"`, `"state":"ACCEPTED"`, `"amount":"1"`}, tt.want...)
			for _, w := range want {
				if !strings.Contains(got, w) {
					t.Errorf("decoded deposits JSON missing %s: %s", w, got)
				}
			}
		})
	}
}

// CreateDepositAddress must retain the async acknowledgement success and message.
func TestCreateDepositAddress_AsyncAck_Retained(t *testing.T) {
	c := newJSONTestClient(t, `{"success":true,"message":"BTC 입금 주소를 생성 중 입니다."}`)

	resp, err := c.CreateDepositAddress(context.Background(), &upbit.CreateDepositAddressRequest{
		Currency: "BTC",
		NetType:  "BTC",
	})
	if err != nil {
		t.Fatalf("CreateDepositAddress returned error: %v", err)
	}

	got := marshalJSON(t, resp)
	for _, want := range []string{
		`"success":true`,
		`"message":"BTC 입금 주소를 생성 중 입니다."`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("decoded deposit address JSON missing %s: %s", want, got)
		}
	}
}

// CreateDepositAddress must still decode the completed address response shape.
func TestCreateDepositAddress_CompletedAddress_Decodes(t *testing.T) {
	c := newJSONTestClient(t, `{"currency":"BTC","net_type":"BTC","deposit_address":"bc1qexample","secondary_address":"secondary"}`)

	resp, err := c.CreateDepositAddress(context.Background(), &upbit.CreateDepositAddressRequest{
		Currency: "BTC",
		NetType:  "BTC",
	})
	if err != nil {
		t.Fatalf("CreateDepositAddress returned error: %v", err)
	}

	got := marshalJSON(t, resp)
	for _, want := range []string{
		`"currency":"BTC"`,
		`"net_type":"BTC"`,
		`"deposit_address":"bc1qexample"`,
		`"secondary_address":"secondary"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("decoded deposit address JSON missing %s: %s", want, got)
		}
	}
}

// WithdrawKrw must retain net_type alongside the existing response fields.
func TestWithdrawKrw_NetType_Retained(t *testing.T) {
	c := newJSONTestClient(t, `{"type":"withdraw","uuid":"u","currency":"KRW","net_type":"BTC","txid":"t","state":"waiting","created_at":"2024-01-01T00:00:00","done_at":null,"amount":"10000","fee":"0","transaction_type":"default","is_cancelable":false}`)

	resp, err := c.WithdrawKrw(context.Background(), &upbit.WithdrawKrwRequest{Amount: "10000"})
	if err != nil {
		t.Fatalf("WithdrawKrw returned error: %v", err)
	}

	got := marshalJSON(t, resp)
	for _, want := range []string{
		`"type":"withdraw"`,
		`"uuid":"u"`,
		`"currency":"KRW"`,
		`"net_type":"BTC"`,
		`"txid":"t"`,
		`"state":"waiting"`,
		`"amount":"10000"`,
		`"fee":"0"`,
		`"transaction_type":"default"`,
		`"is_cancelable":false`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("decoded withdraw JSON missing %s: %s", want, got)
		}
	}
}
