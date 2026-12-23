package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// allOrdersStub 은 /api/v3/allOrders 를 흉내내는 로컬 서버입니다.
// 요청한 limit 을 그대로 지키고, 최신 limit 건을 고른 뒤 newestFirst 에 따라
// 최신 주문부터 또는 오래된 주문부터 돌려줍니다.
type allOrdersStub struct {
	t           *testing.T
	orders      []Order
	newestFirst bool

	mu       sync.Mutex
	requests []url.Values
}

func newAllOrdersStubServerWithOrder(t *testing.T, orders []Order, newestFirst bool) (*Client, *allOrdersStub) {
	t.Helper()

	stub := &allOrdersStub{t: t, orders: orders, newestFirst: newestFirst}
	srv := httptest.NewServer(http.HandlerFunc(stub.handle))
	t.Cleanup(srv.Close)

	c := NewClient("test-api-key", "test-secret-key", WithBaseURL(srv.URL))
	return c, stub
}

func (s *allOrdersStub) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != "/api/v3/allOrders" {
		http.NotFound(w, r)
		return
	}

	q := r.URL.Query()
	s.mu.Lock()
	s.requests = append(s.requests, q)
	s.mu.Unlock()

	limit := 500
	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			http.Error(w, "invalid limit", http.StatusBadRequest)
			return
		}
		limit = v
	}

	startTime, _ := strconv.ParseInt(q.Get("startTime"), 10, 64)
	endTime, _ := strconv.ParseInt(q.Get("endTime"), 10, 64)

	matches := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		if startTime > 0 && o.Time < startTime {
			continue
		}
		if endTime > 0 && o.Time > endTime {
			continue
		}
		matches = append(matches, o)
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Time != matches[j].Time {
			return matches[i].Time > matches[j].Time
		}
		return matches[i].OrderID > matches[j].OrderID
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	if !s.newestFirst {
		for i, j := 0, len(matches)-1; i < j; i, j = i+1, j-1 {
			matches[i], matches[j] = matches[j], matches[i]
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(matches); err != nil {
		s.t.Logf("encode response: %v", err)
	}
}

func (s *allOrdersStub) requestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *allOrdersStub) recordedRequests() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]url.Values(nil), s.requests...)
}

func assertNoOrderIDRequests(t *testing.T, stub *allOrdersStub) {
	t.Helper()

	for i, q := range stub.recordedRequests() {
		if q.Get("orderId") != "" {
			t.Fatalf("요청 %d 이 orderId=%q 를 보냈습니다 (orderId 커서를 쓰지 않아야 합니다)", i, q.Get("orderId"))
		}
	}
}

func stubClosedOrder(id, timeMs int64) Order {
	return Order{Symbol: "BTCUSDT", OrderID: id, Status: OrderStatusFilled, Time: timeMs}
}

func closedOrderIDs(orders []Order) []int64 {
	ids := make([]int64, len(orders))
	for i, o := range orders {
		ids[i] = o.OrderID
	}
	return ids
}

func formatOrderIDs(ids []int64) string {
	const edge = 8
	if len(ids) <= edge*2 {
		return fmt.Sprint(ids)
	}
	return fmt.Sprintf("%v ... %v (총 %d건)", ids[:edge], ids[len(ids)-edge:], len(ids))
}

func assertOrderIDs(t *testing.T, got []Order, want []int64) {
	t.Helper()

	gotIDs := closedOrderIDs(got)
	if len(gotIDs) != len(want) {
		t.Fatalf("got %d orders (ids=%s), want %d (ids=%s)",
			len(gotIDs), formatOrderIDs(gotIDs), len(want), formatOrderIDs(want))
	}
	for i := range want {
		if gotIDs[i] != want[i] {
			t.Fatalf("orderIds = %s, want %s", formatOrderIDs(gotIDs), formatOrderIDs(want))
		}
	}
}

func assertOrdersEqual(t *testing.T, got, want []Order) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("got %d orders (ids=%s), want %d (ids=%s)",
			len(got), formatOrderIDs(closedOrderIDs(got)), len(want), formatOrderIDs(closedOrderIDs(want)))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("order[%d] = {id=%d time=%d status=%s}, want {id=%d time=%d status=%s} (got ids=%s, want ids=%s)",
				i, got[i].OrderID, got[i].Time, got[i].Status,
				want[i].OrderID, want[i].Time, want[i].Status,
				formatOrderIDs(closedOrderIDs(got)), formatOrderIDs(closedOrderIDs(want)))
		}
	}
}

func assertClosedOrdersDeterministic(t *testing.T, orders []Order) {
	t.Helper()

	seen := make(map[int64]struct{}, len(orders))
	for i, order := range orders {
		if _, ok := seen[order.OrderID]; ok {
			t.Fatalf("중복 orderId %d: ids=%s", order.OrderID, formatOrderIDs(closedOrderIDs(orders)))
		}
		seen[order.OrderID] = struct{}{}
		if i == 0 {
			continue
		}
		prev := orders[i-1]
		if prev.Time > order.Time || (prev.Time == order.Time && prev.OrderID > order.OrderID) {
			t.Fatalf("정렬이 오래된 순이 아닙니다: order[%d]=%+v, order[%d]=%+v",
				i-1, prev, i, order)
		}
	}
}

// oracleClosedOrders 는 ListClosedOrders 의 계약(상태/기간 필터, 최신 limit 건,
// 시각·주문 ID 오름차순)을 구현과 독립적으로 계산합니다.
func oracleClosedOrders(orders []Order, req *ListClosedOrdersRequest) []Order {
	states := req.States
	if len(states) == 0 {
		states = []string{OrderStatusFilled, OrderStatusCanceled, OrderStatusExpired, OrderStatusRejected, OrderStatusExpiredInMatch}
	}
	allowed := make(map[string]struct{}, len(states))
	for _, state := range states {
		allowed[state] = struct{}{}
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 500
	}

	matched := make([]Order, 0, len(orders))
	for _, order := range orders {
		if _, ok := allowed[order.Status]; !ok {
			continue
		}
		if req.StartTime > 0 && order.Time < req.StartTime {
			continue
		}
		if req.EndTime > 0 && order.Time > req.EndTime {
			continue
		}
		matched = append(matched, order)
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].Time != matched[j].Time {
			return matched[i].Time < matched[j].Time
		}
		return matched[i].OrderID < matched[j].OrderID
	})
	if len(matched) > limit {
		matched = matched[len(matched)-limit:]
	}
	return matched
}

func forEachPageOrder(t *testing.T, fn func(t *testing.T, newestFirst bool)) {
	t.Helper()

	for _, mode := range []struct {
		name        string
		newestFirst bool
	}{
		{name: "oldest-first", newestFirst: false},
		{name: "newest-first", newestFirst: true},
	} {
		mode := mode
		t.Run(mode.name, func(t *testing.T) {
			fn(t, mode.newestFirst)
		})
	}
}

// listClosedOrdersBothPageOrders 는 같은 주문 목록을 오래된 순 페이지 서버와
// 최신 순 페이지 서버로 각각 조회해 결과가 오라클과 일치하고 서로 같은지 확인합니다.
func listClosedOrdersBothPageOrders(t *testing.T, orders []Order, req *ListClosedOrdersRequest) ([]Order, *allOrdersStub, *allOrdersStub) {
	t.Helper()

	oldestClient, oldestStub := newAllOrdersStubServerWithOrder(t, orders, false)
	gotOldest, err := oldestClient.ListClosedOrders(context.Background(), req)
	if err != nil {
		t.Fatalf("oldest-first 서버 ListClosedOrders: %v", err)
	}
	newestClient, newestStub := newAllOrdersStubServerWithOrder(t, orders, true)
	gotNewest, err := newestClient.ListClosedOrders(context.Background(), req)
	if err != nil {
		t.Fatalf("newest-first 서버 ListClosedOrders: %v", err)
	}

	want := oracleClosedOrders(orders, req)
	assertOrdersEqual(t, gotOldest, want)
	assertOrdersEqual(t, gotNewest, want)
	assertOrdersEqual(t, gotNewest, gotOldest)
	assertClosedOrdersDeterministic(t, gotOldest)
	return gotOldest, oldestStub, newestStub
}

// TestListClosedOrders_SameMillisecondBoundaryRepro 는 최근 미체결 주문 5건 뒤에
// 같은 밀리초의 종료 주문 8건이 있을 때, 첫 페이지 경계에 걸린 같은 밀리초 주문을
// 건너뛰지 않고 두 번의 요청으로 모두 모으는지 확인합니다.
// 기존 구현은 endTime 을 oldest-1ms 로 되돌려 3건만 돌려줍니다.
func TestListClosedOrders_SameMillisecondBoundaryRepro(t *testing.T) {
	const (
		boundaryTime = int64(1_700_000_000_000)
		newestTime   = int64(1_700_000_001_000)
	)

	orders := make([]Order, 0, 13)
	for id := int64(1); id <= 8; id++ {
		orders = append(orders, stubClosedOrder(id, boundaryTime))
	}
	for id := int64(9); id <= 13; id++ {
		orders = append(orders, Order{Symbol: "BTCUSDT", OrderID: id, Status: OrderStatusNew, Time: newestTime})
	}
	req := &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  8,
	}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err != nil {
			t.Fatalf("ListClosedOrders: %v", err)
		}

		assertOrdersEqual(t, got, oracleClosedOrders(orders, req))
		assertOrderIDs(t, got, []int64{1, 2, 3, 4, 5, 6, 7, 8})
		assertClosedOrdersDeterministic(t, got)
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 2 {
			t.Fatalf("요청 횟수 = %d, want 2", n)
		}
		reqs := stub.recordedRequests()
		if reqs[1].Get("endTime") != strconv.FormatInt(boundaryTime, 10) {
			t.Fatalf("두 번째 endTime = %q, want %d (경계 밀리초 포함)", reqs[1].Get("endTime"), boundaryTime)
		}
		if reqs[1].Get("limit") != "11" {
			t.Fatalf("두 번째 limit = %q, want 11 (8 + 이미 본 같은 시각 3건)", reqs[1].Get("limit"))
		}
	})
}

// TestListClosedOrders_SameMillisecondBoundaryAcrossMilliseconds 는 경계 밀리초에
// 여러 주문이 걸쳐 있고 앞쪽에 미체결 주문, 뒤쪽에 더 오래된 주문이 섞여 있어도
// 같은 밀리초 주문을 모두 모으는지 확인합니다.
func TestListClosedOrders_SameMillisecondBoundaryAcrossMilliseconds(t *testing.T) {
	const (
		olderTime    = int64(1_700_000_000_000)
		boundaryTime = int64(1_700_000_001_000)
		newestTime   = int64(1_700_000_002_000)
	)

	orders := make([]Order, 0, 16)
	for id := int64(1); id <= 5; id++ {
		orders = append(orders, stubClosedOrder(id, olderTime))
	}
	for id := int64(6); id <= 13; id++ {
		orders = append(orders, stubClosedOrder(id, boundaryTime))
	}
	for id := int64(14); id <= 16; id++ {
		orders = append(orders, Order{Symbol: "BTCUSDT", OrderID: id, Status: OrderStatusNew, Time: newestTime})
	}
	req := &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  8,
	}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err != nil {
			t.Fatalf("ListClosedOrders: %v", err)
		}

		assertOrdersEqual(t, got, oracleClosedOrders(orders, req))
		assertOrderIDs(t, got, []int64{6, 7, 8, 9, 10, 11, 12, 13})
		assertClosedOrdersDeterministic(t, got)
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 2 {
			t.Fatalf("요청 횟수 = %d, want 2", n)
		}
		reqs := stub.recordedRequests()
		if reqs[1].Get("endTime") != strconv.FormatInt(boundaryTime, 10) {
			t.Fatalf("두 번째 endTime = %q, want %d", reqs[1].Get("endTime"), boundaryTime)
		}
		if reqs[1].Get("limit") != "13" {
			t.Fatalf("두 번째 limit = %q, want 13 (8 + 이미 본 같은 시각 5건)", reqs[1].Get("limit"))
		}
	})
}

// TestListClosedOrders_TwoOrdersOneRequest 는 주문이 2건뿐인 흔한 경우에
// 페이지를 더 요청하지 않는지 확인합니다.
func TestListClosedOrders_TwoOrdersOneRequest(t *testing.T) {
	orders := []Order{
		stubClosedOrder(1, 1_000),
		stubClosedOrder(2, 2_000),
	}
	req := &ListClosedOrdersRequest{Symbol: "BTCUSDT"}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err != nil {
			t.Fatalf("ListClosedOrders: %v", err)
		}

		assertOrdersEqual(t, got, oracleClosedOrders(orders, req))
		assertOrderIDs(t, got, []int64{1, 2})
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 1 {
			t.Fatalf("요청 횟수 = %d, want 1", n)
		}
		req := stub.recordedRequests()[0]
		if req.Get("limit") != "500" {
			t.Fatalf("limit = %q, want 500 (문서 기본값)", req.Get("limit"))
		}
	})
}

// TestListClosedOrders_StartTimeRecentOrdersOneRequest 는 오래된 주문이 많아도
// StartTime 이후 주문만 짧게 돌아오면 한 번의 요청으로 끝내는지 확인합니다.
func TestListClosedOrders_StartTimeRecentOrdersOneRequest(t *testing.T) {
	const startTime = int64(4_000)

	orders := make([]Order, 0, 50_000)
	for id := int64(1); id <= 49_998; id++ {
		orders = append(orders, stubClosedOrder(id, 1_000))
	}
	orders = append(orders, stubClosedOrder(49_999, 5_000), stubClosedOrder(50_000, 6_000))
	req := &ListClosedOrdersRequest{
		Symbol:    "BTCUSDT",
		StartTime: startTime,
	}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err != nil {
			t.Fatalf("ListClosedOrders: %v", err)
		}

		assertOrdersEqual(t, got, oracleClosedOrders(orders, req))
		assertOrderIDs(t, got, []int64{49_999, 50_000})
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 1 {
			t.Fatalf("요청 횟수 = %d, want 1", n)
		}
		if got := stub.recordedRequests()[0].Get("startTime"); got != strconv.FormatInt(startTime, 10) {
			t.Fatalf("startTime = %q, want %d", got, startTime)
		}
	})
}

// TestListClosedOrders_SameMillisecondOverMaxPageReturnsError 는 같은 밀리초 주문이
// 페이지 최대(1000건)를 넘어 더 진행할 수 없을 때 조용히 일부만 돌려주지 않고
// 오류를 반환하는지 확인합니다.
func TestListClosedOrders_SameMillisecondOverMaxPageReturnsError(t *testing.T) {
	const sameTime = int64(1_700_000_000_000)

	orders := make([]Order, 0, 1001)
	for id := int64(1); id <= 1000; id++ {
		orders = append(orders, stubClosedOrder(id, sameTime))
	}
	orders = append(orders, Order{Symbol: "BTCUSDT", OrderID: 1001, Status: OrderStatusNew, Time: sameTime})
	req := &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  1000,
	}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err == nil {
			t.Fatalf("err = nil, want 같은 밀리초 주문을 모두 모을 수 없다는 오류 (orders=%d)", len(got))
		}
		if !strings.Contains(err.Error(), "같은 밀리초") {
			t.Fatalf("err = %v, want 같은 밀리초 오류", err)
		}
		if got != nil {
			t.Fatalf("orders = %d, want nil on error", len(got))
		}
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 2 {
			t.Fatalf("요청 횟수 = %d, want 2", n)
		}
		for i, q := range stub.recordedRequests() {
			if q.Get("limit") != "1000" {
				t.Fatalf("요청 %d limit = %q, want 1000 (문서 최대)", i, q.Get("limit"))
			}
		}
	})
}

// TestListClosedOrders_PageRequestLimitCappedAt1000 는 요청 Limit 이 1000을 넘어도
// allOrders 페이지 요청은 문서 최대인 1000건으로 자르고, 필요한 개수는 여러 페이지로
// 채우는지 확인합니다.
func TestListClosedOrders_PageRequestLimitCappedAt1000(t *testing.T) {
	const total = 1200

	orders := make([]Order, 0, total)
	for id := int64(1); id <= total; id++ {
		orders = append(orders, stubClosedOrder(id, id*1_000))
	}
	req := &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  total,
	}

	forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
		c, stub := newAllOrdersStubServerWithOrder(t, orders, newestFirst)

		got, err := c.ListClosedOrders(context.Background(), req)
		if err != nil {
			t.Fatalf("ListClosedOrders: %v", err)
		}
		assertOrdersEqual(t, got, oracleClosedOrders(orders, req))
		assertClosedOrdersDeterministic(t, got)
		if got[0].OrderID != 1 || got[len(got)-1].OrderID != total {
			t.Fatalf("orderIds = %d..%d, want 1..%d", got[0].OrderID, got[len(got)-1].OrderID, total)
		}
		assertNoOrderIDRequests(t, stub)
		if n := stub.requestCount(); n != 2 {
			t.Fatalf("요청 횟수 = %d, want 2", n)
		}
		for i, q := range stub.recordedRequests() {
			if q.Get("limit") != "1000" {
				t.Fatalf("요청 %d limit = %q, want 1000 (문서 최대)", i, q.Get("limit"))
			}
		}
	})
}

// TestListClosedOrders_StopsWhenServerRepeatsPage 는 서버가 파라미터를 무시하고
// 같은 페이지를 반복해도 무한 루프에 빠지지 않는지 확인합니다.
func TestListClosedOrders_StopsWhenServerRepeatsPage(t *testing.T) {
	const sameTime = int64(1_700_000_000_000)

	page := []Order{
		{Symbol: "BTCUSDT", OrderID: 4, Status: OrderStatusNew, Time: sameTime},
		{Symbol: "BTCUSDT", OrderID: 3, Status: OrderStatusNew, Time: sameTime},
		{Symbol: "BTCUSDT", OrderID: 2, Status: OrderStatusNew, Time: sameTime},
		{Symbol: "BTCUSDT", OrderID: 1, Status: OrderStatusNew, Time: sameTime},
	}
	stub := &allOrdersStub{t: t, orders: page}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// limit/endTime/startTime 을 모두 무시하고 항상 같은 4건을 돌려줍니다.
		stub.mu.Lock()
		stub.requests = append(stub.requests, r.URL.Query())
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(srv.Close)

	c := NewClient("test-api-key", "test-secret-key", WithBaseURL(srv.URL))

	got, err := c.ListClosedOrders(context.Background(), &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  4,
	})
	if err != nil {
		t.Fatalf("ListClosedOrders: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
	assertNoOrderIDRequests(t, stub)
	if n := stub.requestCount(); n != 2 {
		t.Fatalf("요청 횟수 = %d, want 2 (무한 루프 방지)", n)
	}
}

// TestListClosedOrders_NewestClosedOrdersAcrossPages 는 서버가 최근 limit 건을 골라
// 오래된 순으로 돌려줄 때, 두 번째 페이지 앞쪽의 오래된 주문이 아니라 페이지 전체에서
// 최신 종료 주문을 골라야 하는지 확인합니다.
func TestListClosedOrders_NewestClosedOrdersAcrossPages(t *testing.T) {
	const baseTime = int64(1_700_000_000_000)

	makeOrders := func(openFrom int64) []Order {
		orders := make([]Order, 0, 12)
		for id := int64(1); id <= 12; id++ {
			status := OrderStatusFilled
			if openFrom > 0 && id >= openFrom {
				status = OrderStatusNew
			}
			orders = append(orders, Order{
				Symbol:  "BTCUSDT",
				OrderID: id,
				Status:  status,
				Time:    baseTime + id*1_000,
			})
		}
		return orders
	}

	tests := []struct {
		name         string
		orders       []Order
		limit        int
		wantIDs      []int64
		wantRequests int
	}{
		{
			name:         "단일 페이지 공통 결과 순서 유지",
			orders:       makeOrders(0),
			limit:        4,
			wantIDs:      []int64{9, 10, 11, 12},
			wantRequests: 1,
		},
		{
			name:         "마지막 주문만 미체결",
			orders:       makeOrders(12),
			limit:        4,
			wantIDs:      []int64{8, 9, 10, 11},
			wantRequests: 2,
		},
		{
			name:         "마지막 세 주문 미체결",
			orders:       makeOrders(10),
			limit:        4,
			wantIDs:      []int64{6, 7, 8, 9},
			wantRequests: 2,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			req := &ListClosedOrdersRequest{
				Symbol: "BTCUSDT",
				Limit:  tc.limit,
			}
			var results [][]Order
			forEachPageOrder(t, func(t *testing.T, newestFirst bool) {
				c, stub := newAllOrdersStubServerWithOrder(t, tc.orders, newestFirst)

				got, err := c.ListClosedOrders(context.Background(), req)
				if err != nil {
					t.Fatalf("ListClosedOrders: %v", err)
				}
				assertOrdersEqual(t, got, oracleClosedOrders(tc.orders, req))
				assertOrderIDs(t, got, tc.wantIDs)
				assertClosedOrdersDeterministic(t, got)
				assertNoOrderIDRequests(t, stub)
				if n := stub.requestCount(); n != tc.wantRequests {
					t.Fatalf("요청 횟수 = %d, want %d", n, tc.wantRequests)
				}
				results = append(results, got)
			})
			if len(results) == 2 {
				assertOrdersEqual(t, results[1], results[0])
			}
		})
	}
}

// TestListClosedOrders_PageOrderIndependentOracle 는 경계 재조회, 여러 페이지,
// 같은 밀리초, startTime/endTime/상태 필터, limit 1000 상한을 오래된 순/최신 순
// 페이지 서버 모두에서 오라클과 정확히 같은 주문 목록으로 확인합니다.
func TestListClosedOrders_PageOrderIndependentOracle(t *testing.T) {
	const baseTime = int64(1_700_000_000_000)

	boundaryOrders := make([]Order, 0, 13)
	for id := int64(1); id <= 8; id++ {
		boundaryOrders = append(boundaryOrders, stubClosedOrder(id, baseTime))
	}
	for id := int64(9); id <= 13; id++ {
		boundaryOrders = append(boundaryOrders, Order{
			Symbol:  "BTCUSDT",
			OrderID: id,
			Status:  OrderStatusNew,
			Time:    baseTime + 1_000,
		})
	}

	mixedOrders := []Order{
		{Symbol: "BTCUSDT", OrderID: 1, Status: OrderStatusFilled, Time: baseTime + 1_000},
		{Symbol: "BTCUSDT", OrderID: 2, Status: OrderStatusNew, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 3, Status: OrderStatusCanceled, Time: baseTime + 3_000},
		{Symbol: "BTCUSDT", OrderID: 4, Status: OrderStatusExpired, Time: baseTime + 4_000},
		{Symbol: "BTCUSDT", OrderID: 5, Status: OrderStatusRejected, Time: baseTime + 5_000},
		{Symbol: "BTCUSDT", OrderID: 6, Status: OrderStatusPartiallyFilled, Time: baseTime + 6_000},
		{Symbol: "BTCUSDT", OrderID: 7, Status: OrderStatusExpiredInMatch, Time: baseTime + 7_000},
		{Symbol: "BTCUSDT", OrderID: 8, Status: OrderStatusFilled, Time: baseTime + 8_000},
		{Symbol: "BTCUSDT", OrderID: 9, Status: OrderStatusNew, Time: baseTime + 9_000},
		{Symbol: "BTCUSDT", OrderID: 10, Status: OrderStatusFilled, Time: baseTime + 10_000},
	}

	sameMsMixed := []Order{
		{Symbol: "BTCUSDT", OrderID: 1, Status: OrderStatusFilled, Time: baseTime + 1_000},
		{Symbol: "BTCUSDT", OrderID: 2, Status: OrderStatusFilled, Time: baseTime + 1_000},
		{Symbol: "BTCUSDT", OrderID: 3, Status: OrderStatusFilled, Time: baseTime + 1_000},
		{Symbol: "BTCUSDT", OrderID: 4, Status: OrderStatusFilled, Time: baseTime + 1_000},
		{Symbol: "BTCUSDT", OrderID: 5, Status: OrderStatusFilled, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 6, Status: OrderStatusFilled, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 7, Status: OrderStatusFilled, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 8, Status: OrderStatusNew, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 9, Status: OrderStatusFilled, Time: baseTime + 2_000},
		{Symbol: "BTCUSDT", OrderID: 10, Status: OrderStatusNew, Time: baseTime + 3_000},
	}

	capOrders := make([]Order, 0, 1250)
	for id := int64(1); id <= 1200; id++ {
		capOrders = append(capOrders, stubClosedOrder(id, baseTime+id*1_000))
	}
	for id := int64(1201); id <= 1250; id++ {
		capOrders = append(capOrders, Order{
			Symbol:  "BTCUSDT",
			OrderID: id,
			Status:  OrderStatusNew,
			Time:    baseTime + id*1_000,
		})
	}

	tests := []struct {
		name         string
		orders       []Order
		req          *ListClosedOrdersRequest
		wantRequests int
	}{
		{
			name:   "같은 밀리초 경계 재조회",
			orders: boundaryOrders,
			req:    &ListClosedOrdersRequest{Symbol: "BTCUSDT", Limit: 8},
		},
		{
			name:   "시작/종료 시각과 상태 필터",
			orders: mixedOrders,
			req: &ListClosedOrdersRequest{
				Symbol:    "BTCUSDT",
				StartTime: baseTime + 2_000,
				EndTime:   baseTime + 9_000,
				Limit:     4,
			},
		},
		{
			name:   "사용자 지정 상태 필터",
			orders: mixedOrders,
			req: &ListClosedOrdersRequest{
				Symbol: "BTCUSDT",
				States: []string{OrderStatusCanceled, OrderStatusExpired},
				Limit:  2,
			},
		},
		{
			name:   "같은 밀리초와 미체결 혼합",
			orders: sameMsMixed,
			req:    &ListClosedOrdersRequest{Symbol: "BTCUSDT", Limit: 5},
		},
		{
			name:         "limit 1000 상한과 미체결 혼합",
			orders:       capOrders,
			req:          &ListClosedOrdersRequest{Symbol: "BTCUSDT", Limit: 1200},
			wantRequests: 2,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got, oldestStub, newestStub := listClosedOrdersBothPageOrders(t, tc.orders, tc.req)
			assertOrdersEqual(t, got, oracleClosedOrders(tc.orders, tc.req))

			for _, stub := range []*allOrdersStub{oldestStub, newestStub} {
				assertNoOrderIDRequests(t, stub)
				if tc.wantRequests > 0 && stub.requestCount() != tc.wantRequests {
					t.Fatalf("요청 횟수 = %d, want %d", stub.requestCount(), tc.wantRequests)
				}
			}
		})
	}
}

// TestListClosedOrders_RandomizedOracleBothPageOrders 는 같은 밀리초와 미체결 주문이
// 섞인 여러 페이지 조회를 오래된 순/최신 순 페이지 서버 모두에서 오라클과 비교합니다.
func TestListClosedOrders_RandomizedOracleBothPageOrders(t *testing.T) {
	const baseTime = int64(1_700_000_000_000)
	statuses := []string{
		OrderStatusNew,
		OrderStatusPartiallyFilled,
		OrderStatusFilled,
		OrderStatusCanceled,
		OrderStatusExpired,
		OrderStatusRejected,
		OrderStatusExpiredInMatch,
	}

	state := uint64(0x9e3779b97f4a7c15)
	next := func() uint64 {
		state = state*6364136223846793005 + 1442695040888963407
		return state >> 33
	}

	for tc := 0; tc < 40; tc++ {
		tc := tc
		t.Run(strconv.Itoa(tc), func(t *testing.T) {
			orders := make([]Order, 0, 40)
			for i := 0; i < 40; i++ {
				orders = append(orders, Order{
					Symbol:  "BTCUSDT",
					OrderID: int64(i + 1),
					Status:  statuses[next()%uint64(len(statuses))],
					Time:    baseTime + int64(next()%10)*1_000,
				})
			}

			req := &ListClosedOrdersRequest{
				Symbol: "BTCUSDT",
				Limit:  1 + int(next()%20),
			}
			if next()%2 == 0 {
				req.StartTime = baseTime + int64(next()%4)*1_000
			}
			if next()%2 == 0 {
				req.EndTime = baseTime + int64(4+next()%6)*1_000
			}
			if next()%4 == 0 {
				req.States = []string{OrderStatusFilled, OrderStatusCanceled}
			}

			listClosedOrdersBothPageOrders(t, orders, req)
		})
	}
}
