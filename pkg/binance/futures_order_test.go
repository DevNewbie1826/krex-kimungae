package binance

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// validateFuturesNewOrder 는 서버가 거부할 조합을 요청 전에 막아야 합니다.
func TestValidateFuturesNewOrder(t *testing.T) {
	base := func() *FuturesNewOrderRequest {
		return &FuturesNewOrderRequest{
			Symbol: "BTCUSDT", Side: FuturesSideSell,
			Type: FuturesOrderTypeLimit, TimeInForce: TimeInForceGTC,
			Quantity: "0.001", Price: "60000",
		}
	}

	cases := []struct {
		name    string
		mutate  func(*FuturesNewOrderRequest)
		wantErr string
	}{
		{"정상 지정가", func(r *FuturesNewOrderRequest) {}, ""},
		{"정상 시장가", func(r *FuturesNewOrderRequest) {
			r.Type = FuturesOrderTypeMarket
			r.TimeInForce = ""
			r.Price = ""
		}, ""},
		{"symbol 없음", func(r *FuturesNewOrderRequest) { r.Symbol = "" }, "symbol"},
		{"side 오류", func(r *FuturesNewOrderRequest) { r.Side = "HOLD" }, "side 는"},
		{"지정가에 price 없음", func(r *FuturesNewOrderRequest) { r.Price = "" }, "price"},
		{"지정가에 timeInForce 없음", func(r *FuturesNewOrderRequest) { r.TimeInForce = "" }, "timeInForce"},
		{"수량 숫자 아님", func(r *FuturesNewOrderRequest) { r.Quantity = "abc" }, "숫자"},
		// 헤지 모드에서 reduceOnly 를 보내면 서버가 -1106 으로 거부합니다.
		{"헤지모드+reduceOnly", func(r *FuturesNewOrderRequest) {
			r.PositionSide = PositionSideShort
			r.ReduceOnly = "true"
		}, "함께 사용할 수 없습니다"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := base()
			c.mutate(req)
			err := validateFuturesNewOrder(req)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("에러 없어야 하는데: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("에러가 나야 하는데 nil 입니다 (want %q)", c.wantErr)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %q; %q 를 포함해야 합니다", err.Error(), c.wantErr)
			}
		})
	}
}

// 숏 진입은 side=SELL 이어야 합니다. BUY 로 나가면 헤지가 아니라 반대 방향 베팅이 됩니다.
func TestFuturesShortIsSell(t *testing.T) {
	if FuturesSideSell != "SELL" {
		t.Fatalf("숏 진입 방향 상수 = %q; SELL 이어야 합니다", FuturesSideSell)
	}
}

func TestFuturesNewOrderQuery(t *testing.T) {
	q := futuresNewOrderQuery(&FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideSell, PositionSide: PositionSideShort,
		Type: FuturesOrderTypeLimit, TimeInForce: TimeInForceGTC,
		Quantity: "0.001", Price: "60000", NewClientOrderID: "h-1-s",
		NewOrderRespType: FuturesRespTypeRESULT,
	})
	want := map[string]string{
		"symbol": "BTCUSDT", "side": "SELL", "positionSide": "SHORT",
		"type": "LIMIT", "timeInForce": "GTC", "quantity": "0.001",
		"price": "60000", "newClientOrderId": "h-1-s", "newOrderRespType": "RESULT",
	}
	for k, v := range want {
		if got, _ := q[k].(string); got != v {
			t.Errorf("query[%q] = %q; want %q", k, got, v)
		}
	}
	if _, ok := q["reduceOnly"]; ok {
		t.Error("헤지 모드에서 reduceOnly 를 보내면 안 됩니다")
	}
}

// # 회귀: 시장가 주문의 즉시 응답은 avgPrice 를 비워서 온다
//
// RESULT 를 요청해도 비어 옵니다(실측: status=FILLED, avgPrice="").
// 호출자가 그 값을 그대로 쓰면 체결 단가가 0 이 되고, 숏 손익이
// 진입가 전액만큼 이익으로 부풀려집니다. 주문 ID 로 재조회해 채웁니다.
func TestNewOrder_FillsAvgPriceFromFollowUpQuery(t *testing.T) {
	var log futuresRequestLog
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			// 즉시 응답: 체결됐지만 단가가 비어 있음 (실제 거래소 동작)
			_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED",
				"executedQty":"0.002","origQty":"0.002","avgPrice":"","cumQuote":""}`))
			return
		}
		// 재조회: 실제 단가가 채워져 있음
		_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED",
			"executedQty":"0.002","origQty":"0.002","avgPrice":"58021.70","cumQuote":"116.0434"}`))
	}))
	defer srv.Close()

	c := NewFuturesClient("k", "s")
	c.BaseUrl = srv.URL
	o, err := c.NewOrder(context.Background(), &FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
	})
	if err != nil {
		t.Fatalf("주문: %v", err)
	}
	if o.AvgPrice != "58021.70" {
		t.Fatalf("avgPrice 가 채워지지 않았습니다: %q (재조회 %d회)", o.AvgPrice, len(log.snapshot()))
	}
	if o.CumQuote != "116.0434" {
		t.Fatalf("cumQuote 가 채워지지 않았습니다: %q", o.CumQuote)
	}
	if o.AvgPriceLookupError != nil {
		t.Fatalf("AvgPriceLookupError = %v; 재조회 성공 시 nil 이어야 합니다", o.AvgPriceLookupError)
	}
	requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order", "GET /fapi/v1/order"})
}

const futuresPostOrderBody = `{"orderId":777,"clientOrderId":"cid-1","symbol":"BTCUSDT","side":"BUY","positionSide":"BOTH","type":"MARKET","status":"FILLED","price":"0","avgPrice":"","origQty":"0.002","executedQty":"0.002","cumQuote":"","reduceOnly":false,"timeInForce":"GTC","workingType":"CONTRACT_PRICE","updateTime":1700000000000}`

func wantPostOrderResult() FuturesOrder {
	return FuturesOrder{
		OrderID:       777,
		ClientOrderID: "cid-1",
		Symbol:        "BTCUSDT",
		Side:          FuturesSideBuy,
		PositionSide:  PositionSideBoth,
		Type:          FuturesOrderTypeMarket,
		Status:        OrderStatusFilled,
		Price:         "0",
		OrigQty:       "0.002",
		ExecutedQty:   "0.002",
		TimeInForce:   TimeInForceGTC,
		WorkingType:   "CONTRACT_PRICE",
		UpdateTime:    1700000000000,
	}
}

func requireOrderResult(t *testing.T, got *FuturesOrder, want FuturesOrder) {
	t.Helper()
	if got == nil {
		t.Fatal("NewOrder returned nil order")
	}
	gotCopy := *got
	gotCopy.AvgPriceLookupError = nil
	if !reflect.DeepEqual(gotCopy, want) {
		t.Fatalf("order result = %+v; want %+v (AvgPriceLookupError 제외)", gotCopy, want)
	}
}

func requireRequestPaths(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request paths = %v; want %v", got, want)
	}
}

type futuresRequestLog struct {
	mu    sync.Mutex
	paths []string
}

func (l *futuresRequestLog) record(r *http.Request) {
	l.mu.Lock()
	l.paths = append(l.paths, r.Method+" "+r.URL.Path)
	l.mu.Unlock()
}

func (l *futuresRequestLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.paths...)
}

// 시장가 FILLED 주문의 후속 재조회가 실패해도 주문은 이미 접수된 결과이므로
// NewOrder 는 err == nil 로 주문 결과를 그대로 돌려주고, 실패 원인만
// AvgPriceLookupError 에 남겨야 합니다. 호출자는 이 필드로 재조회 실패를
// 확인할 수 있어야 합니다.
func TestNewOrder_FollowUpLookupFailureReportsCauseAndPreservesOrder(t *testing.T) {
	cases := []struct {
		name     string
		handle   func(t *testing.T, w http.ResponseWriter, r *http.Request)
		checkErr func(t *testing.T, err error)
	}{
		{
			name: "HTTP 500",
			handle: func(t *testing.T, w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":-1000,"msg":"internal error"}`))
			},
			checkErr: func(t *testing.T, err error) {
				if !strings.Contains(err.Error(), "상태 코드 500") {
					t.Fatalf("err = %q; 상태 코드 500 을 보존해야 합니다", err.Error())
				}
				if !IsCode(err, -1000) {
					t.Fatalf("err = %v; Binance 코드 -1000 을 풀어낼 수 있어야 합니다", err)
				}
			},
		},
		{
			name: "HTTP 429",
			handle: func(t *testing.T, w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"code":-1003,"msg":"Too many requests"}`))
			},
			checkErr: func(t *testing.T, err error) {
				if !IsCode(err, -1003) {
					t.Fatalf("err = %v; Binance 코드 -1003 을 풀어낼 수 있어야 합니다", err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var log futuresRequestLog
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				log.record(r)
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost {
					_, _ = w.Write([]byte(futuresPostOrderBody))
					return
				}
				tc.handle(t, w, r)
			}))
			defer srv.Close()

			c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))
			order, err := c.NewOrder(context.Background(), &FuturesNewOrderRequest{
				Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
			})
			if err != nil {
				t.Fatalf("NewOrder error = %v; 주문 접수 후 재조회 실패는 err == nil 이어야 합니다", err)
			}
			requireOrderResult(t, order, wantPostOrderResult())
			if order.AvgPrice != "" {
				t.Fatalf("AvgPrice = %q; 재조회 실패 시 빈 문자열이어야 합니다", order.AvgPrice)
			}
			if order.AvgPriceLookupError == nil {
				t.Fatal("AvgPriceLookupError = nil; 재조회 실패 원인이 담겨야 합니다")
			}
			if !strings.Contains(order.AvgPriceLookupError.Error(), "체결 평균 단가 재조회 실패") {
				t.Fatalf("AvgPriceLookupError = %q; 재조회 실패 문맥을 포함해야 합니다", order.AvgPriceLookupError.Error())
			}
			tc.checkErr(t, order.AvgPriceLookupError)
			requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order", "GET /fapi/v1/order"})
		})
	}
}

// 후속 재조회가 200 이어도 avgPrice 가 비어 있으면 주문 결과는 유지한 채
// AvgPriceLookupError 로 알려야 합니다.
func TestNewOrder_FollowUpEmptyAvgPriceReportsCauseAndPreservesOrder(t *testing.T) {
	var log futuresRequestLog
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(futuresPostOrderBody))
			return
		}
		_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED","avgPrice":"","origQty":"0.002","executedQty":"0.002","cumQuote":"116.0434"}`))
	}))
	defer srv.Close()

	c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))
	order, err := c.NewOrder(context.Background(), &FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
	})
	if err != nil {
		t.Fatalf("NewOrder error = %v; err == nil 이어야 합니다", err)
	}
	requireOrderResult(t, order, wantPostOrderResult())
	if order.AvgPrice != "" {
		t.Fatalf("AvgPrice = %q; 빈 문자열이어야 합니다", order.AvgPrice)
	}
	if order.AvgPriceLookupError == nil {
		t.Fatal("AvgPriceLookupError = nil; 빈 avgPrice 원인이 담겨야 합니다")
	}
	if !strings.Contains(order.AvgPriceLookupError.Error(), "avgPrice") {
		t.Fatalf("AvgPriceLookupError = %q; 빈 avgPrice 원인을 설명해야 합니다", order.AvgPriceLookupError.Error())
	}
	requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order", "GET /fapi/v1/order"})
}

// 후속 GetOrder 는 호출자의 ctx 를 따라야 하며, 호출자 deadline 이 지나면
// 더 오래 기다리지 않고 주문 결과와 함께 AvgPriceLookupError 를 반환해야 합니다.
func TestNewOrder_FollowUpTimeoutFollowsCallerContext(t *testing.T) {
	var log futuresRequestLog
	getStarted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(futuresPostOrderBody))
			return
		}
		getStarted <- struct{}{}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED","avgPrice":"58021.70","cumQuote":"116.0434"}`))
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))
	start := time.Now()
	order, err := c.NewOrder(ctx, &FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("NewOrder error = %v; err == nil 이어야 합니다", err)
	}
	requireOrderResult(t, order, wantPostOrderResult())
	if order.AvgPrice != "" {
		t.Fatalf("AvgPrice = %q; 빈 문자열이어야 합니다", order.AvgPrice)
	}
	if order.AvgPriceLookupError == nil {
		t.Fatal("AvgPriceLookupError = nil; ctx deadline 원인이 담겨야 합니다")
	}
	if !errors.Is(order.AvgPriceLookupError, context.DeadlineExceeded) {
		t.Fatalf("AvgPriceLookupError = %v; context.DeadlineExceeded 를 풀어낼 수 있어야 합니다", order.AvgPriceLookupError)
	}
	if elapsed >= 800*time.Millisecond {
		t.Fatalf("NewOrder took %v; caller deadline(200ms)을 넘겨 서버 응답(3s)을 기다렸습니다", elapsed)
	}
	select {
	case <-getStarted:
	default:
		t.Fatal("후속 GET /fapi/v1/order 가 시작되지 않았습니다")
	}
	requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order", "GET /fapi/v1/order"})
}

// 호출자가 ctx 를 취소하면 후속 재조회도 즉시 취소되어야 하고,
// 주문 결과는 그대로 반환되어야 합니다.
func TestNewOrder_FollowUpCancelFollowsCallerContext(t *testing.T) {
	var log futuresRequestLog
	getStarted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(futuresPostOrderBody))
			return
		}
		getStarted <- struct{}{}
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))
	type result struct {
		order *FuturesOrder
		err   error
	}
	done := make(chan result, 1)
	go func() {
		order, err := c.NewOrder(ctx, &FuturesNewOrderRequest{
			Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
		})
		done <- result{order: order, err: err}
	}()
	select {
	case <-getStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("후속 GET /fapi/v1/order 가 시작되지 않았습니다")
	}
	start := time.Now()
	cancel()
	var got result
	select {
	case got = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ctx 취소 후 NewOrder 가 반환되지 않았습니다")
	}
	elapsed := time.Since(start)
	if got.err != nil {
		t.Fatalf("NewOrder error = %v; err == nil 이어야 합니다", got.err)
	}
	requireOrderResult(t, got.order, wantPostOrderResult())
	if got.order.AvgPrice != "" {
		t.Fatalf("AvgPrice = %q; 빈 문자열이어야 합니다", got.order.AvgPrice)
	}
	if got.order.AvgPriceLookupError == nil {
		t.Fatal("AvgPriceLookupError = nil; ctx 취소 원인이 담겨야 합니다")
	}
	if !errors.Is(got.order.AvgPriceLookupError, context.Canceled) {
		t.Fatalf("AvgPriceLookupError = %v; context.Canceled 를 풀어낼 수 있어야 합니다", got.order.AvgPriceLookupError)
	}
	if elapsed >= time.Second {
		t.Fatalf("ctx 취소 후 반환까지 %v 걸렸습니다", elapsed)
	}
	requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order", "GET /fapi/v1/order"})
}

// 재조회가 필요 없는 주문(비-FILLED 이거나 즉시 응답에 AvgPrice 가 이미 있는 경우)은
// GET /fapi/v1/order 를 추가로 보내지 않아야 하고 AvgPriceLookupError 도 nil 이어야 합니다.
func TestNewOrder_NoFollowUpWhenLookupNotNeeded(t *testing.T) {
	filledWithAvg := wantPostOrderResult()
	filledWithAvg.AvgPrice = "58021.70"
	filledWithAvg.CumQuote = "116.0434"

	newOrder := wantPostOrderResult()
	newOrder.Status = "NEW"
	newOrder.ExecutedQty = "0.000"

	cases := []struct {
		name      string
		postBody  string
		wantOrder FuturesOrder
	}{
		{
			name:      "FILLED 이고 즉시 avgPrice 가 있음",
			postBody:  `{"orderId":777,"clientOrderId":"cid-1","symbol":"BTCUSDT","side":"BUY","positionSide":"BOTH","type":"MARKET","status":"FILLED","price":"0","avgPrice":"58021.70","origQty":"0.002","executedQty":"0.002","cumQuote":"116.0434","reduceOnly":false,"timeInForce":"GTC","workingType":"CONTRACT_PRICE","updateTime":1700000000000}`,
			wantOrder: filledWithAvg,
		},
		{
			name:      "비-FILLED 상태",
			postBody:  `{"orderId":777,"clientOrderId":"cid-1","symbol":"BTCUSDT","side":"BUY","positionSide":"BOTH","type":"MARKET","status":"NEW","price":"0","avgPrice":"","origQty":"0.002","executedQty":"0.000","cumQuote":"","reduceOnly":false,"timeInForce":"GTC","workingType":"CONTRACT_PRICE","updateTime":1700000000000}`,
			wantOrder: newOrder,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var log futuresRequestLog
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				log.record(r)
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost {
					_, _ = w.Write([]byte(tc.postBody))
					return
				}
				t.Errorf("불필요한 후속 요청: %s %s", r.Method, r.URL.Path)
			}))
			defer srv.Close()

			c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))
			order, err := c.NewOrder(context.Background(), &FuturesNewOrderRequest{
				Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
			})
			if err != nil {
				t.Fatalf("NewOrder error = %v", err)
			}
			requireOrderResult(t, order, tc.wantOrder)
			if order.AvgPriceLookupError != nil {
				t.Fatalf("AvgPriceLookupError = %v; 재조회가 필요 없으면 nil 이어야 합니다", order.AvgPriceLookupError)
			}
			requireRequestPaths(t, log.snapshot(), []string{"POST /fapi/v1/order"})
		})
	}
}

func TestFuturesOrder_JSONOmitsAvgPriceLookupError(t *testing.T) {
	order := wantPostOrderResult()
	order.AvgPriceLookupError = errors.New("재조회 실패")
	data, err := json.Marshal(order)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	body := string(data)
	if strings.Contains(body, "AvgPriceLookupError") || strings.Contains(body, "avgPriceLookupError") {
		t.Fatalf("JSON 에 AvgPriceLookupError 가 포함되었습니다: %s", body)
	}
	if !strings.Contains(body, `"avgPrice":""`) || !strings.Contains(body, `"orderId":777`) {
		t.Fatalf("JSON 에 기존 주문 필드가 빠졌습니다: %s", body)
	}
}
