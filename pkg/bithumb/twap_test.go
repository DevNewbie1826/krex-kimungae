package bithumb

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// 6. A-2 경로 수정: TWAP 주문은 /v1/twap으로 전송 (NOT /v2/twap)
func TestTwapOrderRequest_PathIsV1Twap(t *testing.T) {
	var gotPath, gotMethod string
	var authHeader string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotMethod = req.Method
		authHeader = req.Header.Get("Authorization")
		return newResponse(http.StatusOK, `{"algo_order_id":"twap-123"}`), nil
	})

	resp, err := client.TwapOrderRequest(context.Background(), TwapOrderRequest{
		Market:    "KRW-BTC",
		Side:      SideBid,
		Price:     "50000000",
		Volume:    "0.001",
		Duration:  "600",
		Frequency: "60",
	})
	if err != nil {
		t.Fatalf("TwapOrderRequest returned error: %v", err)
	}
	if gotPath != "/v1/twap" {
		t.Errorf("path mismatch: got=%q want=/v1/twap", gotPath)
	}
	if strings.Contains(gotPath, "/v2/twap") {
		t.Errorf("path must NOT be /v2/twap, got=%q", gotPath)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method mismatch: got=%q", gotMethod)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing auth header on TWAP POST: got=%q", authHeader)
	}
	verifyJWTSignature(t, strings.TrimPrefix(authHeader, "Bearer "), "test-secret-key")
	if resp == nil || resp.AlgoOrderID != "twap-123" {
		t.Errorf("decoded TWAP response mismatch: %+v", resp)
	}
}

// 7. A-8 파라미터 수정: ListTwapOrders OrderBy=asc -> 쿼리에 order_by=asc
func TestListTwapOrders_OrderByAsc_QueryHasOrderByAsc(t *testing.T) {
	var rawQuery, gotPath string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		gotPath = req.URL.Path
		return newResponse(http.StatusOK, `{
			"has_next": true,
			"next_key": "cursor-2",
			"orders": [
				{"uuid":"u1","side":"bid","price":"50000000","state":"wait","market":"KRW-BTC","created_at":"2024-01-15T00:00:00","volume":"0.001","finished_at":"","total_order_count":1,"total_trades_count":1,"progress_count":1,"total_executed_amount":"50000","total_executed_volume":"0.001","avg_trade_price":"50000000","canceled_at":"","cancel_type":""}
			]
		}`), nil
	})

	resp, err := client.ListTwapOrders(context.Background(), ListTwapOrdersRequest{
		Market:  "KRW-BTC",
		OrderBy: OrderByAsc,
	})
	if err != nil {
		t.Fatalf("ListTwapOrders returned error: %v", err)
	}
	if gotPath != "/v1/twap" {
		t.Errorf("path mismatch: got=%q want=/v1/twap", gotPath)
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		t.Fatalf("parse captured query %q: %v", rawQuery, err)
	}
	if got := q.Get("order_by"); got != "asc" {
		t.Errorf("order_by mismatch: got=%q want=asc (raw query=%q)", got, rawQuery)
	}
	if got := q.Get("market"); got != "KRW-BTC" {
		t.Errorf("market mismatch: got=%q (raw query=%q)", got, rawQuery)
	}
	if !resp.HasNext || resp.NextKey != "cursor-2" || len(resp.Data) != 1 {
		t.Fatalf("decoded response mismatch: %+v", resp)
	}
	if resp.Data[0].UUID != "u1" || resp.Data[0].State != OrderStateWait {
		t.Errorf("decoded order info mismatch: %+v", resp.Data[0])
	}
}

// 9. B-20: pkg/bithumb에는 포인터 요청 파라미터가 없어(모든 요청이 값 전달) nil *Request가
// 발생할 수 없습니다. 값 시맨틱스로 인해 빈(제로값) 요청도 패닉 없이 안전하게 처리됨을 고정합니다.
func TestListTwapOrders_ZeroValueRequest_NoPanic(t *testing.T) {
	var rawQuery string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{"has_next":false,"next_key":"","orders":[]}`), nil
	})

	resp, err := client.ListTwapOrders(context.Background(), ListTwapOrdersRequest{})
	if err != nil {
		t.Fatalf("zero-value request returned error: %v", err)
	}
	if rawQuery != "" {
		t.Errorf("zero-value request must send no query params, got=%q", rawQuery)
	}
	if resp == nil || resp.HasNext || len(resp.Data) != 0 {
		t.Errorf("decoded response mismatch: %+v", resp)
	}
}
