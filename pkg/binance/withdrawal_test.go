package binance_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

type recordedWithdrawalRequest struct {
	method   string
	path     string
	rawQuery string
	query    url.Values
}

type withdrawalRequestLog struct {
	mu       sync.Mutex
	requests []recordedWithdrawalRequest
}

func (l *withdrawalRequestLog) add(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests = append(l.requests, recordedWithdrawalRequest{
		method:   r.Method,
		path:     r.URL.Path,
		rawQuery: r.URL.RawQuery,
		query:    r.URL.Query(),
	})
}

func (l *withdrawalRequestLog) all() []recordedWithdrawalRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]recordedWithdrawalRequest(nil), l.requests...)
}

// newWithdrawalTestClient 는 127.0.0.1 로컬 서버가 고정 JSON 본문을 돌려주도록 하고,
// 그 서버가 받은 요청을 기록하는 클라이언트를 만듭니다. (가짜 키만 사용)
func newWithdrawalTestClient(t *testing.T, body string) (*binance.Client, *withdrawalRequestLog) {
	t.Helper()
	log := &withdrawalRequestLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))
	return client, log
}

func assertNoTxIDQueryParam(t *testing.T, req recordedWithdrawalRequest) {
	t.Helper()
	if _, ok := req.query["txId"]; ok || strings.Contains(strings.ToLower(req.rawQuery), "txid=") {
		t.Fatalf("문서에 없는 txId 파라미터가 전송됐습니다: %q", req.rawQuery)
	}
}

// newWithdrawalLimitServer 는 요청의 limit 값만큼 앞쪽 레코드만 돌려주어,
// 실제 Binance 처럼 limit 범위 밖 레코드가 조회되지 않는 상황을 재현합니다.
func newWithdrawalLimitServer(t *testing.T, records []binance.Withdraw) (*binance.Client, *withdrawalRequestLog) {
	t.Helper()
	log := &withdrawalRequestLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		result := records
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				http.Error(w, "invalid limit", http.StatusBadRequest)
				return
			}
			if n < len(result) {
				result = result[:n]
			}
		}
		body, err := json.Marshal(result)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))
	return client, log
}

func makeWithdrawalRecords(n int) []binance.Withdraw {
	records := make([]binance.Withdraw, n)
	for i := range records {
		records[i] = binance.Withdraw{
			ID:              strconv.Itoa(i + 1),
			Coin:            "BTC",
			Amount:          "0.1",
			TxID:            fmt.Sprintf("tx-%03d", i+1),
			WithdrawOrderID: fmt.Sprintf("order-%03d", i+1),
		}
	}
	return records
}

// TestListWithdrawals_TxIDFiltersWithoutUndocumentedParam 는 TxID 필터가 문서에 없는
// txId 파라미터를 보내지 않고, 응답에 섞인 다른 txId 레코드를 제외하는지 확인합니다.
func TestListWithdrawals_TxIDFiltersWithoutUndocumentedParam(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"other-tx","withdrawOrderId":"order-1"},
		{"id":"2","coin":"BTC","amount":"0.5","txId":"abc","withdrawOrderId":"order-2"}
	]`
	client, log := newWithdrawalTestClient(t, body)

	withdrawals, err := client.ListWithdrawals(context.Background(), &binance.ListWithdrawalsRequest{
		Coin: "BTC", TxID: "abc", Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	if requests[0].method != http.MethodGet || requests[0].path != "/sapi/v1/capital/withdraw/history" {
		t.Fatalf("요청 = %s %s, want GET /sapi/v1/capital/withdraw/history", requests[0].method, requests[0].path)
	}
	assertNoTxIDQueryParam(t, requests[0])

	if len(withdrawals) != 1 || withdrawals[0].TxID != "abc" || withdrawals[0].ID != "2" {
		t.Fatalf("withdrawals = %+v, want only the txId=abc record", withdrawals)
	}
}

// TestListWithdrawals_SendsDocumentedQueryParams 는 문서화된 조회 파라미터가 그대로
// 전송되는지 확인합니다. (txId 만 제거되고 나머지 필터/페이징은 유지)
func TestListWithdrawals_SendsDocumentedQueryParams(t *testing.T) {
	const body = `[{"id":"2","coin":"BTC","amount":"0.5","txId":"abc","withdrawOrderId":"order-2"}]`
	client, log := newWithdrawalTestClient(t, body)

	_, err := client.ListWithdrawals(context.Background(), &binance.ListWithdrawalsRequest{
		Coin:            "BTC",
		TxID:            "abc",
		WithdrawOrderID: "order-2",
		Status:          6,
		StartTime:       1700000000000,
		EndTime:         1700000100000,
		Offset:          2,
		Limit:           10,
	})
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	assertNoTxIDQueryParam(t, requests[0])

	want := map[string]string{
		"coin":            "BTC",
		"withdrawOrderId": "order-2",
		"status":          "6",
		"startTime":       "1700000000000",
		"endTime":         "1700000100000",
		"offset":          "2",
		"limit":           "10",
	}
	for key, value := range want {
		if got := requests[0].query.Get(key); got != value {
			t.Errorf("%s = %q, want %q (query=%q)", key, got, value, requests[0].rawQuery)
		}
	}
}

// TestListWithdrawals_WithdrawOrderIDFiltersMismatchedRecords 는 서버가
// withdrawOrderId 필터를 무시하고 다른 레코드를 돌려줘도 응답에 섞이지 않는지 확인합니다.
func TestListWithdrawals_WithdrawOrderIDFiltersMismatchedRecords(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"other-tx","withdrawOrderId":"other-order"},
		{"id":"2","coin":"BTC","amount":"0.5","txId":"some-tx","withdrawOrderId":"wanted-order"}
	]`
	client, log := newWithdrawalTestClient(t, body)

	withdrawals, err := client.ListWithdrawals(context.Background(), &binance.ListWithdrawalsRequest{
		Coin: "BTC", WithdrawOrderID: "wanted-order",
	})
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	if got := requests[0].query.Get("withdrawOrderId"); got != "wanted-order" {
		t.Fatalf("withdrawOrderId = %q, want wanted-order", got)
	}
	if len(withdrawals) != 1 || withdrawals[0].WithdrawOrderID != "wanted-order" {
		t.Fatalf("withdrawals = %+v, want only the withdrawOrderId=wanted-order record", withdrawals)
	}
}

// TestListWithdrawals_WithoutFiltersReturnsAllRecords 는 필터를 주지 않으면
// 서버 응답을 그대로 반환하는 기존 동작을 보존하는지 확인합니다.
func TestListWithdrawals_WithoutFiltersReturnsAllRecords(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"tx-1"},
		{"id":"2","coin":"BTC","amount":"2.0","txId":"tx-2"}
	]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawals, err := client.ListWithdrawals(context.Background(), &binance.ListWithdrawalsRequest{Coin: "BTC"})
	if err != nil {
		t.Fatalf("ListWithdrawals: %v", err)
	}
	if len(withdrawals) != 2 {
		t.Fatalf("len = %d, want 2", len(withdrawals))
	}
}

// TestGetWithdrawal_MismatchedTxIDIsNotFound 는 요청한 TxID 와 다른 레코드만 왔을 때
// 첫 레코드를 반환하지 않고 ErrNotFound 를 감싼 오류를 내는지 확인합니다.
func TestGetWithdrawal_MismatchedTxIDIsNotFound(t *testing.T) {
	const body = `[{"id":"1","coin":"BTC","amount":"1.0","txId":"other-tx"}]`
	client, log := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin: "BTC", TxID: "wanted-tx",
	})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (withdrawal=%+v)", withdrawal)
	}
	if !errors.Is(err, binance.ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
	if withdrawal != nil {
		t.Fatalf("withdrawal = %+v, want nil", withdrawal)
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	assertNoTxIDQueryParam(t, requests[0])
}

// TestGetWithdrawal_MismatchedWithdrawOrderIDIsNotFound 는 TxID 없이
// WithdrawOrderID 만 지정했는데 다른 레코드가 왔을 때도 ErrNotFound 를 반환하는지 확인합니다.
func TestGetWithdrawal_MismatchedWithdrawOrderIDIsNotFound(t *testing.T) {
	const body = `[{"id":"1","coin":"BTC","amount":"1.0","txId":"some-tx","withdrawOrderId":"other-id"}]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin: "BTC", WithdrawOrderID: "wanted-id",
	})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (withdrawal=%+v)", withdrawal)
	}
	if !errors.Is(err, binance.ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetWithdrawal_RequiresBothFiltersToMatch 는 TxID 와 WithdrawOrderID 를 모두
// 지정했을 때 한쪽만 맞는 레코드는 반환하지 않는지 확인합니다.
func TestGetWithdrawal_RequiresBothFiltersToMatch(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"wanted-tx","withdrawOrderId":"other-id"},
		{"id":"2","coin":"BTC","amount":"2.0","txId":"other-tx","withdrawOrderId":"wanted-id"}
	]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin:            "BTC",
		TxID:            "wanted-tx",
		WithdrawOrderID: "wanted-id",
	})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (withdrawal=%+v)", withdrawal)
	}
	if !errors.Is(err, binance.ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetWithdrawal_SelectsRecordMatchingFilters 는 요청과 일치하는 레코드가
// 첫 항목이 아니어도 그 레코드를 반환하는지 확인합니다.
func TestGetWithdrawal_SelectsRecordMatchingFilters(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"9.9","txId":"other-tx","withdrawOrderId":"other-id"},
		{"id":"2","coin":"BTC","amount":"0.5","txId":"wanted-tx","withdrawOrderId":"wanted-id"}
	]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin:            "BTC",
		TxID:            "wanted-tx",
		WithdrawOrderID: "wanted-id",
	})
	if err != nil {
		t.Fatalf("GetWithdrawal: %v", err)
	}
	if withdrawal.ID != "2" || withdrawal.TxID != "wanted-tx" ||
		withdrawal.WithdrawOrderID != "wanted-id" || withdrawal.Amount != "0.5" {
		t.Fatalf("withdrawal = %+v, want the wanted-tx/wanted-id record", withdrawal)
	}
}

// TestGetWithdrawal_ReturnsMatchingTxIDWhenFirstRecordDiffers 는 TxID 만 지정했을 때
// 첫 항목이 다른 txId 여도 요청한 레코드를 찾아 반환하는지 확인합니다.
func TestGetWithdrawal_ReturnsMatchingTxIDWhenFirstRecordDiffers(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"other-tx"},
		{"id":"2","coin":"BTC","amount":"0.5","txId":"wanted-tx"}
	]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin: "BTC", TxID: "wanted-tx",
	})
	if err != nil {
		t.Fatalf("GetWithdrawal: %v", err)
	}
	if withdrawal.TxID != "wanted-tx" || withdrawal.ID != "2" {
		t.Fatalf("withdrawal = %+v, want the wanted-tx record", withdrawal)
	}
}

// TestGetWithdrawal_NoFilterReturnsFirstRecord 는 필터를 지정하지 않으면
// 기존처럼 첫 레코드를 반환하는지 확인합니다.
func TestGetWithdrawal_NoFilterReturnsFirstRecord(t *testing.T) {
	const body = `[
		{"id":"1","coin":"BTC","amount":"1.0","txId":"first-tx"},
		{"id":"2","coin":"BTC","amount":"2.0","txId":"second-tx"}
	]`
	client, _ := newWithdrawalTestClient(t, body)

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{Coin: "BTC"})
	if err != nil {
		t.Fatalf("GetWithdrawal: %v", err)
	}
	if withdrawal.TxID != "first-tx" {
		t.Fatalf("TxID = %q, want first-tx", withdrawal.TxID)
	}
}

// TestGetWithdrawal_LimitDefaultsToMax1000 는 Limit 을 생략하면 문서 최대값(1000)으로
// 조회해 101번째 이후 레코드도 찾는지 확인합니다. (기본 100이면 120번째를 놓침)
func TestGetWithdrawal_LimitDefaultsToMax1000(t *testing.T) {
	client, log := newWithdrawalLimitServer(t, makeWithdrawalRecords(150))

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin:            "BTC",
		TxID:            "tx-120",
		WithdrawOrderID: "order-120",
	})
	if err != nil {
		t.Fatalf("GetWithdrawal: %v", err)
	}
	if withdrawal.ID != "120" || withdrawal.TxID != "tx-120" || withdrawal.WithdrawOrderID != "order-120" {
		t.Fatalf("withdrawal = %+v, want the 120th record", withdrawal)
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	if got := requests[0].query.Get("limit"); got != "1000" {
		t.Fatalf("limit = %q, want 1000 (문서 최대값)", got)
	}
}

// TestGetWithdrawal_ExplicitLimitKeepsValueAndReportsRange 는 호출자가 Limit 을 지정하면
// 그 값으로만 조회하고, 못 찾은 오류에 조회 범위 한계와 기본 90일 기간 안내가 담기는지 확인합니다.
func TestGetWithdrawal_ExplicitLimitKeepsValueAndReportsRange(t *testing.T) {
	client, log := newWithdrawalLimitServer(t, makeWithdrawalRecords(150))

	withdrawal, err := client.GetWithdrawal(context.Background(), &binance.GetWithdrawalRequest{
		Coin:  "BTC",
		TxID:  "tx-120",
		Limit: 100,
	})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound within limit=100 range (withdrawal=%+v)", withdrawal)
	}
	if !errors.Is(err, binance.ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
	if withdrawal != nil {
		t.Fatalf("withdrawal = %+v, want nil", withdrawal)
	}
	msg := err.Error()
	for _, want := range []string{"조회한 범위", "기본 최근 90일", "limit=100", "요청과 일치하는 출금 기록", "출금이 없었다는 뜻은 아닙니다"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("err = %q, want it to contain %q", msg, want)
		}
	}

	requests := log.all()
	if len(requests) != 1 {
		t.Fatalf("요청 횟수 = %d, want 1", len(requests))
	}
	if got := requests[0].query.Get("limit"); got != "100" {
		t.Fatalf("limit = %q, want 100 (호출자가 지정한 값 유지)", got)
	}
}
