package bithumb

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestWithdrawalQueries_WireAndDecode(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		call  func(*Client) (any, error)
		path  string
		query string
		body  string
		want  any
	}{
		{
			name: "chance",
			call: func(c *Client) (any, error) {
				return c.AvailableWithdrawInformation(ctx, AvailableWithdrawInformationRequest{Currency: "BTC", NetType: "BTC"})
			},
			path: "/v1/withdraws/chance", query: "currency=BTC&net_type=BTC",
			body: `{"currency":{"code":"BTC"}}`,
			want: &AvailableWithdrawInformationResponse{Currency: map[string]any{"code": "BTC"}},
		},
		{
			name: "allowed addresses",
			call: func(c *Client) (any, error) { return c.ListAllowedWithdrawAddresses(ctx) },
			path: "/v1/withdraws/coin_addresses",
			body: `[{"currency":"BTC","withdraw_address":"address"}]`,
			want: ListAllowedWithdrawAddressesResponse{{Currency: "BTC", WithdrawAddress: "address"}},
		},
		{
			name: "individual all fields",
			call: func(c *Client) (any, error) {
				return c.GetIndividualWithdraw(ctx, GetIndividualWithdrawRequest{Currency: "BTC", UUID: "u +", Txid: "tx/1"})
			},
			path: "/v1/withdraw", query: "currency=BTC&txid=tx%2F1&uuid=u%20%2B",
			body: `{"uuid":"u +","amount":"0.000001","fee":"0.0000001"}`,
			want: &GetIndividualWithdrawResponse{UUID: "u +", Amount: "0.000001", Fee: "0.0000001"},
		},
		{
			name: "individual zero value",
			call: func(c *Client) (any, error) { return c.GetIndividualWithdraw(ctx, GetIndividualWithdrawRequest{}) },
			path: "/v1/withdraw", query: "currency=", body: `{}`,
			want: &GetIndividualWithdrawResponse{},
		},
		{
			name: "digital asset list all fields",
			call: func(c *Client) (any, error) {
				return c.ListWithdrawals(ctx, ListWithdrawalsRequest{
					Currency: "BTC", State: "DONE", UUIDs: []string{"u +", "u/2"},
					Txids: []string{"t +", "t/2"}, Page: 2, Limit: 3, OrderBy: "asc",
				})
			},
			path:  "/v1/withdraws",
			query: "currency=BTC&limit=3&order_by=asc&page=2&state=DONE&txids[]=t%20%2B&txids[]=t%2F2&uuids[]=u%20%2B&uuids[]=u%2F2",
			body:  `[{"uuid":"u +","amount":"0.000001"}]`,
			want:  ListWithdrawalsResponse{{UUID: "u +", Amount: "0.000001"}},
		},
		{
			name: "digital asset list zero value",
			call: func(c *Client) (any, error) { return c.ListWithdrawals(ctx, ListWithdrawalsRequest{}) },
			path: "/v1/withdraws", body: `[]`, want: ListWithdrawalsResponse{},
		},
		{
			name: "KRW list all fields",
			call: func(c *Client) (any, error) {
				return c.ListKrwWithdrawals(ctx, ListKrwWithdrawalsRequest{
					State: "DONE", UUIDs: []string{"u +", "u/2"}, Txids: []string{"t +", "t/2"},
					Page: 2, Limit: 3, OrderBy: "asc",
				})
			},
			path:  "/v1/withdraws/krw",
			query: "limit=3&order_by=asc&page=2&state=DONE&txids[]=t%20%2B&txids[]=t%2F2&uuids[]=u%20%2B&uuids[]=u%2F2",
			body:  `[{"uuid":"u +","amount":"1000.00"}]`,
			want:  ListKrwWithdrawalsResponse{{UUID: "u +", Amount: "1000.00"}},
		},
		{
			name: "KRW list zero value",
			call: func(c *Client) (any, error) { return c.ListKrwWithdrawals(ctx, ListKrwWithdrawalsRequest{}) },
			path: "/v1/withdraws/krw", body: `[]`, want: ListKrwWithdrawalsResponse{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newStubClient(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != tc.path || req.URL.RawQuery != tc.query {
					t.Errorf("request=%s %s, want GET %s?%s", req.Method, req.URL, tc.path, tc.query)
				}
				if !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") {
					t.Error("missing authorization")
				}
				return newResponse(http.StatusOK, tc.body), nil
			})
			got, err := tc.call(client)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("response=%#v, want %#v", got, tc.want)
			}
		})
	}
}
