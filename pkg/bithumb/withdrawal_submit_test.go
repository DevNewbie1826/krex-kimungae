package bithumb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWithdrawalSubmission_LoopbackWireAndDecode(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(context.Context, *Client) (any, error)
		path string
		body string
		want any
	}{
		{
			name: "digital asset",
			call: func(ctx context.Context, c *Client) (any, error) {
				return c.WithdrawDigitalAsset(ctx, WithdrawDigitalAssetRequest{
					Currency: "BTC", NetType: "BTC", Amount: "0.000001", Address: "address +/",
					SecondaryAddress: "memo", ExchangeName: "exchange", ReceiverType: "corporation",
					ReceiverKoName: "receiver-ko", ReceiverEnName: "receiver-en",
					ReceiverCorpKoName: "corp-ko", ReceiverCorpEnName: "corp-en",
				})
			},
			path: "/v1/withdraws/coin",
			body: `{"address":"address +/","amount":"0.000001","currency":"BTC","exchange_name":"exchange","net_type":"BTC","receiver_corp_en_name":"corp-en","receiver_corp_ko_name":"corp-ko","receiver_en_name":"receiver-en","receiver_ko_name":"receiver-ko","receiver_type":"corporation","secondary_address":"memo"}`,
			want: &WithdrawDigitalAssetResponse{UUID: "withdraw-1", Amount: "0.000001", Fee: "0.0000001"},
		},
		{
			name: "KRW",
			call: func(ctx context.Context, c *Client) (any, error) {
				return c.WithdrawKrw(ctx, WithdrawKrwRequest{Amount: "1000.00", TwoFactorType: "kakao"})
			},
			path: "/v1/withdraws/krw", body: `{"amount":"1000.00","two_factor_type":"kakao"}`,
			want: &WithdrawKrwResponse{UUID: "withdraw-1", Amount: "0.000001", Fee: "0.0000001"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured := make(chan struct {
				req  *http.Request
				body string
				err  error
			}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				captured <- struct {
					req  *http.Request
					body string
					err  error
				}{r, string(body), err}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"uuid":"withdraw-1","amount":"0.000001","fee":"0.0000001"}`); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer server.Close()
			client := NewClient("test-api-key", "test-secret-key")
			client.BaseUrl = server.URL
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			got, err := tc.call(ctx, client)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case received := <-captured:
				if received.err != nil {
					t.Fatal(received.err)
				}
				if received.req.Method != http.MethodPost || received.req.URL.RequestURI() != tc.path || received.body != tc.body {
					t.Fatalf("request=%s %s body=%q, want POST %s body=%q", received.req.Method, received.req.URL, received.body, tc.path, tc.body)
				}
				if received.req.Header.Get("Content-Type") != "application/json" {
					t.Fatalf("Content-Type=%q", received.req.Header.Get("Content-Type"))
				}
				auth := received.req.Header.Get("Authorization")
				if !strings.HasPrefix(auth, "Bearer ") {
					t.Fatalf("authorization=%q", auth)
				}
				verifyJWTSignature(t, strings.TrimPrefix(auth, "Bearer "), "test-secret-key")
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("response=%#v, want %#v", got, tc.want)
			}
		})
	}
}
