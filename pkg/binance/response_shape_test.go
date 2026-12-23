package binance

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// TestListTickers_SingleSymbolReturnsSlice 는 Binance 가 단일 심볼 요청에 객체를
// 반환할 때도 호출 측은 항상 슬라이스를 받는지 확인합니다. (호출 측 분기 제거)
func TestListTickers_SingleSymbolReturnsSlice(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"symbol":"BTCUSDT","lastPrice":"50000.10","priceChangePercent":"1.5"}`), nil
	})

	tickers, err := c.ListTickers(context.Background(), &ListTickersRequest{Symbol: "BTCUSDT"})
	if err != nil {
		t.Fatalf("ListTickers: %v", err)
	}
	if len(tickers) != 1 {
		t.Fatalf("len = %d, want 1", len(tickers))
	}
	if tickers[0].LastPrice != "50000.10" {
		t.Fatalf("lastPrice = %q, want %q", tickers[0].LastPrice, "50000.10")
	}
}

func TestListTickers_MultipleSymbols(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		if !strings.Contains(req.URL.RawQuery, "symbols=") {
			t.Fatalf("symbols 파라미터가 없습니다: %q", req.URL.RawQuery)
		}
		return newResponse(http.StatusOK, `[{"symbol":"BTCUSDT","lastPrice":"1"},{"symbol":"ETHUSDT","lastPrice":"2"}]`), nil
	})

	tickers, err := c.ListTickers(context.Background(), &ListTickersRequest{Symbols: []string{"BTCUSDT", "ETHUSDT"}})
	if err != nil {
		t.Fatalf("ListTickers: %v", err)
	}
	if len(tickers) != 2 {
		t.Fatalf("len = %d, want 2", len(tickers))
	}
}

// TestListCandles_ParsesArrayPositions 는 kline 배열의 위치 기반 파싱이
// 시가/고가/저가/종가/거래량/체결수를 정확히 매핑하는지 확인합니다.
// (Binance 는 객체가 아니라 12원소 배열을 반환하므로 오프셋 실수가 잦습니다.)
func TestListCandles_ParsesArrayPositions(t *testing.T) {
	const body = `[
		[1499040000000,"0.01634790","0.80000000","0.01575800","0.01577100","148976.11427815",
		 1499644799999,"2434.19055334",308,"1756.87402397","28.46694368","0"]
	]`

	var gotQuery string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, body), nil
	})

	candles, err := c.ListCandles(context.Background(), &ListCandlesRequest{
		Symbol: "BTCUSDT", Interval: Interval1m, Limit: 1,
	})
	if err != nil {
		t.Fatalf("ListCandles: %v", err)
	}
	if len(candles) != 1 {
		t.Fatalf("len = %d, want 1", len(candles))
	}

	got := candles[0]
	want := Kline{
		Symbol:              "BTCUSDT",
		Interval:            Interval1m,
		OpenTime:            1499040000000,
		Open:                "0.01634790",
		High:                "0.80000000",
		Low:                 "0.01575800",
		Close:               "0.01577100",
		Volume:              "148976.11427815",
		CloseTime:           1499644799999,
		QuoteAssetVolume:    "2434.19055334",
		TradeCount:          308,
		TakerBuyBaseVolume:  "1756.87402397",
		TakerBuyQuoteVolume: "28.46694368",
	}
	if got != want {
		t.Fatalf("kline = %+v\nwant %+v", got, want)
	}

	if !strings.Contains(gotQuery, "interval=1m") {
		t.Fatalf("interval 이 쿼리에 없습니다: %q", gotQuery)
	}
}

func TestListCandles_RejectsShortArray(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[[1499040000000,"0.1","0.2"]]`), nil
	})

	if _, err := c.ListCandles(context.Background(), &ListCandlesRequest{
		Symbol: "BTCUSDT", Interval: Interval1m,
	}); err == nil {
		t.Fatal("짧은 배열은 에러여야 합니다")
	}
}

// TestListOrderbooks_ParsesPriceQtyPairs 는 [가격, 잔량] 2원소 배열이
// OrderbookEntry 로 정확히 매핑되는지 확인합니다.
func TestListOrderbooks_ParsesPriceQtyPairs(t *testing.T) {
	const body = `{"lastUpdateId":1027024,
		"bids":[["4.00000000","431.00000000"]],
		"asks":[["4.00000200","12.00000000"]]}`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		if !strings.Contains(req.URL.RawQuery, "symbol=BTCUSDT") {
			t.Fatalf("symbol 이 쿼리에 없습니다: %q", req.URL.RawQuery)
		}
		return newResponse(http.StatusOK, body), nil
	})

	books, err := c.ListOrderbooks(context.Background(), &ListOrderbooksRequest{Symbols: []string{"BTCUSDT"}})
	if err != nil {
		t.Fatalf("ListOrderbooks: %v", err)
	}
	if len(books) != 1 {
		t.Fatalf("len = %d, want 1", len(books))
	}

	book := books[0]
	if book.Symbol != "BTCUSDT" {
		t.Fatalf("symbol = %q, want BTCUSDT (응답에 심볼이 없어 요청값을 채워야 함)", book.Symbol)
	}
	if book.LastUpdateID != 1027024 {
		t.Fatalf("lastUpdateId = %d", book.LastUpdateID)
	}
	if len(book.Bids) != 1 || book.Bids[0].Price != "4.00000000" || book.Bids[0].Quantity != "431.00000000" {
		t.Fatalf("bids = %+v", book.Bids)
	}
	if len(book.Asks) != 1 || book.Asks[0].Price != "4.00000200" || book.Asks[0].Quantity != "12.00000000" {
		t.Fatalf("asks = %+v", book.Asks)
	}
}

// TestListClosedOrders_FiltersByState 는 종료 주문 조회가 미체결 주문을 제외하는지 확인합니다.
func TestListClosedOrders_FiltersByState(t *testing.T) {
	const body = `[
		{"symbol":"BTCUSDT","orderId":1,"status":"NEW"},
		{"symbol":"BTCUSDT","orderId":2,"status":"FILLED"},
		{"symbol":"BTCUSDT","orderId":3,"status":"CANCELED"},
		{"symbol":"BTCUSDT","orderId":4,"status":"PARTIALLY_FILLED"}
	]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	orders, err := c.ListClosedOrders(context.Background(), &ListClosedOrdersRequest{Symbol: "BTCUSDT"})
	if err != nil {
		t.Fatalf("ListClosedOrders: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("len = %d, want 2 (FILLED, CANCELED 만)", len(orders))
	}
	if orders[0].OrderID != 2 || orders[1].OrderID != 3 {
		t.Fatalf("orderIds = %d,%d, want 2,3", orders[0].OrderID, orders[1].OrderID)
	}
}

// TestListSymbolRules_ExtractsFilters 는 exchangeInfo 필터에서
// tickSize/stepSize/minNotional 만 뽑아내는지 확인합니다.
func TestListSymbolRules_ExtractsFilters(t *testing.T) {
	const body = `{"timezone":"UTC","serverTime":1,"rateLimits":[],"exchangeFilters":[],"symbols":[
		{"symbol":"BTCUSDT","status":"TRADING","baseAsset":"BTC","quoteAsset":"USDT",
		 "filters":[
			{"filterType":"PRICE_FILTER","minPrice":"0.01000000","maxPrice":"1000000.00000000","tickSize":"0.01000000"},
			{"filterType":"LOT_SIZE","minQty":"0.00001000","maxQty":"9000.00000000","stepSize":"0.00001000"},
			{"filterType":"NOTIONAL","minNotional":"5.00000000","applyMinToMarket":true}
		 ]}
	]}`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	rules, err := c.ListSymbolRules(context.Background(), []string{"BTCUSDT"})
	if err != nil {
		t.Fatalf("ListSymbolRules: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("len = %d, want 1", len(rules))
	}

	want := SymbolRules{
		Symbol: "BTCUSDT", Status: SymbolStatusTrading, BaseAsset: "BTC", QuoteAsset: "USDT",
		TickSize: "0.01000000", MinPrice: "0.01000000", MaxPrice: "1000000.00000000",
		StepSize: "0.00001000", MinQty: "0.00001000", MaxQty: "9000.00000000",
		MinNotional: "5.00000000",
	}
	if rules[0] != want {
		t.Fatalf("rules = %+v\nwant %+v", rules[0], want)
	}
}

// TestListClosedOrders_PagesPastRecentOpenOrders 는 최근 미체결 주문이 limit 을 가득 채워도
// 종료 주문을 찾을 때까지 과거로 페이지를 넘기는지 확인합니다.
// 한 번의 응답만 거르던 구현은 이 상황에서 조용히 0건을 반환했습니다.
func TestListClosedOrders_PagesPastRecentOpenOrders(t *testing.T) {
	const page1 = `[
		{"symbol":"BTCUSDT","orderId":30,"status":"NEW","time":3000},
		{"symbol":"BTCUSDT","orderId":29,"status":"NEW","time":2900}
	]`
	const page2 = `[
		{"symbol":"BTCUSDT","orderId":20,"status":"FILLED","time":2000},
		{"symbol":"BTCUSDT","orderId":19,"status":"CANCELED","time":1900}
	]`

	var endTimes []string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		endTimes = append(endTimes, req.URL.Query().Get("endTime"))
		if len(endTimes) == 1 {
			return newResponse(http.StatusOK, page1), nil
		}
		return newResponse(http.StatusOK, page2), nil
	})

	orders, err := c.ListClosedOrders(context.Background(), &ListClosedOrdersRequest{
		Symbol: "BTCUSDT",
		Limit:  2,
	})
	if err != nil {
		t.Fatalf("ListClosedOrders: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("len = %d, want 2 (두 번째 페이지에서 채워야 합니다)", len(orders))
	}
	if orders[0].OrderID != 19 || orders[1].OrderID != 20 {
		t.Fatalf("orderIds = %d,%d, want 19,20 (오래된 순)", orders[0].OrderID, orders[1].OrderID)
	}
	if len(endTimes) != 2 {
		t.Fatalf("요청 횟수 = %d, want 2 (페이지를 넘겨야 합니다)", len(endTimes))
	}
	if endTimes[1] != "2900" {
		t.Fatalf("두 번째 endTime = %q, want 2900 (경계 밀리초 포함)", endTimes[1])
	}
}

// TestListClosedOrders_StopsWhenHistoryExhausted 는 짧은 페이지를 받으면
// 더 요청하지 않고 끝내는지 확인합니다. (무한 루프 방지)
func TestListClosedOrders_StopsWhenHistoryExhausted(t *testing.T) {
	requests := 0
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		requests++
		return newResponse(http.StatusOK, `[{"symbol":"BTCUSDT","orderId":1,"status":"NEW","time":1000}]`), nil
	})

	orders, err := c.ListClosedOrders(context.Background(), &ListClosedOrdersRequest{Symbol: "BTCUSDT", Limit: 2})
	if err != nil {
		t.Fatalf("ListClosedOrders: %v", err)
	}
	if len(orders) != 0 {
		t.Fatalf("len = %d, want 0", len(orders))
	}
	if requests != 1 {
		t.Fatalf("요청 횟수 = %d, want 1 (짧은 페이지에서 멈춰야 합니다)", requests)
	}
}

// TestGetDeposit_NotFoundIsTypedError 는 결과가 0건일 때 (nil, nil) 이 아니라
// errors.Is(err, ErrNotFound) 로 판별 가능한 에러를 반환하는지 확인합니다.
// (nil, nil) 은 호출 측 nil 역참조로 이어집니다.
func TestGetDeposit_NotFoundIsTypedError(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[]`), nil
	})

	deposit, err := c.GetDeposit(context.Background(), &GetDepositRequest{Coin: "BTC"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (deposit=%v)", deposit)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetWithdrawal_NotFoundIsTypedError 는 출금 조회도 같은 규약을 따르는지 확인합니다.
func TestGetWithdrawal_NotFoundIsTypedError(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[]`), nil
	})

	withdrawal, err := c.GetWithdrawal(context.Background(), &GetWithdrawalRequest{Coin: "BTC"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (withdrawal=%v)", withdrawal)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetDepositChance_UnknownAssetIsTypedError 는 지원하지 않는 자산을 조회했을 때
// 빈 구조체가 아니라 ErrNotFound 를 반환하는지 확인합니다.
// 같은 패키지의 GetDeposit/GetWithdrawal 과 규약을 맞춥니다.
func TestGetDepositChance_UnknownAssetIsTypedError(t *testing.T) {
	const body = `[{"coin":"BTC","networkList":[{"network":"BTC","depositEnable":true}]}]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	info, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{Coin: "NOPE"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (info=%+v)", info)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetDepositChance_UnknownNetworkIsTypedError 는 자산은 있지만 지정한 네트워크가 없을 때
// "입금 불가"로 오인되지 않도록 ErrNotFound 를 반환하는지 확인합니다.
func TestGetDepositChance_UnknownNetworkIsTypedError(t *testing.T) {
	const body = `[{"coin":"BTC","networkList":[{"network":"BTC","depositEnable":true}]}]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	info, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{Coin: "BTC", Network: "ETH"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (info=%+v)", info)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetDepositChance_FiltersToRequestedNetwork 는 네트워크를 지정하면 해당 네트워크만
// 남고, 그 네트워크의 depositEnable 로 입금 가능 여부가 정해지는지 확인합니다.
func TestGetDepositChance_FiltersToRequestedNetwork(t *testing.T) {
	const body = `[{"coin":"BTC","networkList":[
		{"network":"BTC","depositEnable":false},
		{"network":"ETH","depositEnable":true}
	]}]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	info, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{Coin: "BTC", Network: "ETH"})
	if err != nil {
		t.Fatalf("GetDepositChance: %v", err)
	}
	if len(info.Networks) != 1 || info.Networks[0].Network != "ETH" {
		t.Fatalf("networks = %+v, want only ETH", info.Networks)
	}
	if !info.IsDepositPossible {
		t.Fatalf("IsDepositPossible = false, want true (ETH depositEnable=true)")
	}
}

// TestGetOrderChance_UnlistedSymbolIsTypedError 는 상장되지 않은 심볼에서
// 0 값 거래 규칙을 nil 에러로 돌려주지 않는지 확인합니다.
// 0 값 Rules 는 tickSize="" 인 주문을 만들어 서버에서 거부됩니다.
func TestGetOrderChance_UnlistedSymbolIsTypedError(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "commission") {
			return newResponse(http.StatusOK,
				`{"symbol":"NOPE","standardCommission":{"maker":"0.002","taker":"0.003"},"taxCommission":{},"discount":{}}`), nil
		}
		return newResponse(http.StatusOK,
			`{"timezone":"UTC","serverTime":1,"rateLimits":[],"exchangeFilters":[],"symbols":[]}`), nil
	})

	chance, err := c.GetOrderChance(context.Background(), &GetOrderChanceRequest{Symbol: "NOPE"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (chance=%+v)", chance)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestGetOrderChance_CombinesCommissionAndRules 는 두 엔드포인트를 합쳐
// 수수료율과 거래 규칙을 모두 채우는지 확인합니다.
func TestGetOrderChance_CombinesCommissionAndRules(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "commission") {
			return newResponse(http.StatusOK,
				`{"symbol":"BTCUSDT","standardCommission":{"maker":"0.001","taker":"0.002","buyer":"0.001","seller":"0.0015"},"taxCommission":{},"discount":{}}`), nil
		}
		return newResponse(http.StatusOK, `{"timezone":"UTC","serverTime":1,"rateLimits":[],"exchangeFilters":[],"symbols":[
			{"symbol":"BTCUSDT","status":"TRADING","baseAsset":"BTC","quoteAsset":"USDT","filters":[
				{"filterType":"PRICE_FILTER","tickSize":"0.01000000"},
				{"filterType":"LOT_SIZE","stepSize":"0.00001000"},
				{"filterType":"NOTIONAL","minNotional":"5.00000000"}
			]}
		]}`), nil
	})

	chance, err := c.GetOrderChance(context.Background(), &GetOrderChanceRequest{Symbol: "BTCUSDT"})
	if err != nil {
		t.Fatalf("GetOrderChance: %v", err)
	}
	if chance.MakerFee != "0.001" || chance.TakerFee != "0.002" ||
		chance.BuyerFee != "0.001" || chance.SellerFee != "0.0015" {
		t.Fatalf("fees = %+v", chance)
	}
	if chance.Rules.TickSize != "0.01000000" || chance.Rules.StepSize != "0.00001000" ||
		chance.Rules.MinNotional != "5.00000000" {
		t.Fatalf("rules = %+v", chance.Rules)
	}
}

// TestGetDeposit_ReturnsTheTxIDRequested 는 txId 를 지정했을 때 응답 순서와 무관하게
// 그 txId 의 항목을 반환하는지 확인합니다. SAPI 입금 엔드포인트는 공개 문서에 없어
// 정렬 규약을 보장할 수 없으므로 첫 항목을 그대로 쓰면 안 됩니다.
func TestGetDeposit_ReturnsTheTxIDRequested(t *testing.T) {
	// 서버가 다른 txId 를 앞에 두고 응답하는 상황을 재현합니다.
	const body = `[
		{"coin":"BTC","txId":"other-tx","amount":"1.0","network":"BTC","status":1,"insertTime":200},
		{"coin":"BTC","txId":"wanted-tx","amount":"0.5","network":"BTC","status":1,"insertTime":100}
	]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	dep, err := c.GetDeposit(context.Background(), &GetDepositRequest{Coin: "BTC", TxID: "wanted-tx"})
	if err != nil {
		t.Fatalf("GetDeposit: %v", err)
	}
	if dep.TxID != "wanted-tx" {
		t.Fatalf("TxID = %q, want wanted-tx (returned the first row instead of the requested one)", dep.TxID)
	}
}

// TestGetDeposit_TxIDAbsentFromResponseIsTypedError 는 txId 를 지정했는데 응답에
// 그 txId 가 없을 때 엉뚱한 항목을 성공으로 돌려주지 않는지 확인합니다.
func TestGetDeposit_TxIDAbsentFromResponseIsTypedError(t *testing.T) {
	const body = `[{"coin":"BTC","txId":"other-tx","amount":"1.0","network":"BTC","status":1,"insertTime":200}]`

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	dep, err := c.GetDeposit(context.Background(), &GetDepositRequest{Coin: "BTC", TxID: "wanted-tx"})
	if err == nil {
		t.Fatalf("err = nil, want ErrNotFound (got dep=%+v)", dep)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want errors.Is(err, ErrNotFound)", err)
	}
}

// TestQueryBuilders_RejectDocForbiddenCombinations 는 서버가 거부하는 파라미터 조합을
// 요청 전에 걸러내는지 확인합니다. 놓치면 서버가 -1128/-1106 으로 거부하고,
// 호출 측은 원인을 알 수 없는 API 에러만 받습니다.
func TestQueryBuilders_RejectDocForbiddenCombinations(t *testing.T) {
	cases := []struct {
		name  string
		build func() error
	}{
		{"exchangeInfo symbol+symbols", func() error {
			_, err := exchangeInfoQuery(&ListTradingPairsRequest{Symbol: "BTCUSDT", Symbols: []string{"ETHUSDT"}})
			return err
		}},
		{"exchangeInfo symbol+symbolStatus", func() error {
			_, err := exchangeInfoQuery(&ListTradingPairsRequest{Symbol: "BTCUSDT", SymbolStatus: "TRADING"})
			return err
		}},
		{"exchangeInfo symbol+permissions", func() error {
			_, err := exchangeInfoQuery(&ListTradingPairsRequest{Symbol: "BTCUSDT", Permissions: []string{"SPOT"}})
			return err
		}},
		{"exchangeInfo symbols+symbolStatus", func() error {
			_, err := exchangeInfoQuery(&ListTradingPairsRequest{Symbols: []string{"BTCUSDT"}, SymbolStatus: "TRADING"})
			return err
		}},
		{"exchangeInfo symbols+permissions", func() error {
			_, err := exchangeInfoQuery(&ListTradingPairsRequest{Symbols: []string{"BTCUSDT"}, Permissions: []string{"SPOT"}})
			return err
		}},
		{"ticker symbol+symbols", func() error {
			_, err := tickerQuery(&ListTickersRequest{Symbol: "BTCUSDT", Symbols: []string{"ETHUSDT"}})
			return err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.build(); err == nil {
				t.Fatal("err = nil, want the forbidden combination rejected locally")
			}
		})
	}
}

// TestQueryBuilders_AcceptDocLegalCombinations 는 허용된 조합을 막지 않는지 확인합니다.
// 과잉 차단은 정상 요청을 깨뜨리므로, 거부 규칙과 함께 고정합니다.
func TestQueryBuilders_AcceptDocLegalCombinations(t *testing.T) {
	legal := []struct {
		name  string
		build func() (map[string]any, error)
		want  string
	}{
		{"exchangeInfo symbols alone", func() (map[string]any, error) {
			return exchangeInfoQuery(&ListTradingPairsRequest{Symbols: []string{"BTCUSDT", "ETHUSDT"}})
		}, "symbols"},
		{"exchangeInfo symbolStatus alone", func() (map[string]any, error) {
			return exchangeInfoQuery(&ListTradingPairsRequest{SymbolStatus: "TRADING"})
		}, "symbolStatus"},
		{"exchangeInfo permissions alone", func() (map[string]any, error) {
			return exchangeInfoQuery(&ListTradingPairsRequest{Permissions: []string{"SPOT"}})
		}, "permissions"},
		{"ticker symbol alone", func() (map[string]any, error) {
			return tickerQuery(&ListTickersRequest{Symbol: "BTCUSDT"})
		}, "symbol"},
		{"ticker symbols alone", func() (map[string]any, error) {
			return tickerQuery(&ListTickersRequest{Symbols: []string{"BTCUSDT"}})
		}, "symbols"},
		{"ticker empty", func() (map[string]any, error) {
			return tickerQuery(nil)
		}, ""},
	}

	for _, tc := range legal {
		t.Run(tc.name, func(t *testing.T) {
			query, err := tc.build()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want == "" {
				if len(query) != 0 {
					t.Fatalf("query = %v, want empty", query)
				}
				return
			}
			if _, ok := query[tc.want]; !ok {
				t.Fatalf("query = %v, want it to carry %q", query, tc.want)
			}
		})
	}
}

// TestValidateNewOrder_RequiresPerTypeParams 는 주문 유형별 필수 파라미터 누락을
// 요청 전에 잡는지 확인합니다. (rest-api.md:2185-2191 표)
// 놓치면 서버가 -1102/-1106 으로 거부하고 호출 측은 어떤 필드가 빠졌는지 모릅니다.
func TestValidateNewOrder_RequiresPerTypeParams(t *testing.T) {
	missing := []struct {
		name string
		req  *NewOrderRequest
	}{
		{"LIMIT without timeInForce", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit, Quantity: "1", Price: "100"}},
		{"LIMIT without price", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit, TimeInForce: "GTC", Quantity: "1"}},
		{"LIMIT without quantity", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit, TimeInForce: "GTC", Price: "100"}},
		{"MARKET without quantity or quoteOrderQty", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeMarket}},
		{"LIMIT_MAKER without price", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimitMaker, Quantity: "1"}},
		{"STOP_LOSS_LIMIT without timeInForce", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLossLimit, Quantity: "1", Price: "100"}},
		{"STOP_LOSS without quantity", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLoss}},
		{"icebergQty without GTC", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit, TimeInForce: "IOC",
			Quantity: "1", Price: "100", IcebergQty: "0.5"}},
		// STOP/TAKE_PROFIT 계열은 stopPrice 가 트리거입니다 (rest-api.md:2189-2192).
		// stopPrice 없이 보내면 서버가 -1106 으로 거부합니다.
		{"STOP_LOSS without stopPrice", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLoss, Quantity: "1"}},
		{"STOP_LOSS_LIMIT without stopPrice", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLossLimit,
			TimeInForce: "GTC", Quantity: "1", Price: "100"}},
		{"TAKE_PROFIT without stopPrice", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeTakeProfit, Quantity: "1"}},
		{"TAKE_PROFIT_LIMIT without stopPrice", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeTakeProfitLimit,
			TimeInForce: "GTC", Quantity: "1", Price: "100"}},
	}

	for _, tc := range missing {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateNewOrder(tc.req); err == nil {
				t.Fatal("err = nil, want the missing mandatory parameter rejected locally")
			}
		})
	}
}

// TestValidateNewOrder_AcceptsDocumentedShapes 는 문서상 유효한 주문을 막지 않는지 확인합니다.
func TestValidateNewOrder_AcceptsDocumentedShapes(t *testing.T) {
	legal := []struct {
		name string
		req  *NewOrderRequest
	}{
		{"LIMIT", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit, TimeInForce: "GTC",
			Quantity: "1", Price: "100"}},
		{"MARKET with quantity", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeMarket, Quantity: "1"}},
		{"MARKET with quoteOrderQty", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeMarket, QuoteOrderQty: "100"}},
		{"LIMIT_MAKER", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimitMaker, Quantity: "1", Price: "100"}},
		{"STOP_LOSS", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLoss, Quantity: "1", StopPrice: "90"}},
		{"STOP_LOSS_LIMIT", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLossLimit,
			TimeInForce: "GTC", Quantity: "1", Price: "100", StopPrice: "90"}},
		{"TAKE_PROFIT", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeTakeProfit, Quantity: "1", StopPrice: "110"}},
		{"TAKE_PROFIT_LIMIT", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeTakeProfitLimit,
			TimeInForce: "GTC", Quantity: "1", Price: "110", StopPrice: "110"}},
		{"LIMIT_MAKER with icebergQty and GTC", &NewOrderRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimitMaker,
			TimeInForce: "GTC", Quantity: "1", Price: "100", IcebergQty: "0.5"}},
	}

	for _, tc := range legal {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateNewOrder(tc.req); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// TestValidateCancelReplace_AppliesPerTypeParams 는 cancelReplace 경로도
// /api/v3/order 와 같은 유형별 필수 파라미터 규칙을 적용하는지 확인합니다.
// 두 경로가 같은 규칙을 쓰지 않으면, cancelReplace 로만 주문하는 호출 측이
// 서버 -1102/-1106 응답을 받을 때까지 파라미터 누락을 알 수 없습니다.
func TestValidateCancelReplace_AppliesPerTypeParams(t *testing.T) {
	base := func() *CancelReplaceRequest {
		return &CancelReplaceRequest{
			Symbol:            "BTCUSDT",
			Side:              SideBuy,
			Type:              OrderTypeLimit,
			CancelReplaceMode: "STOP_ON_FAILURE",
			CancelOrderID:     1,
		}
	}

	missing := []struct {
		name   string
		mutate func(*CancelReplaceRequest)
	}{
		{"LIMIT without timeInForce", func(r *CancelReplaceRequest) {}},
		{"LIMIT without price", func(r *CancelReplaceRequest) {
			r.TimeInForce, r.Quantity = "GTC", "1"
		}},
		{"MARKET without quantity or quoteOrderQty", func(r *CancelReplaceRequest) {
			r.Type = OrderTypeMarket
		}},
		{"STOP_LOSS without stopPrice", func(r *CancelReplaceRequest) {
			r.Type, r.Quantity = OrderTypeStopLoss, "1"
		}},
		{"STOP_LOSS_LIMIT without stopPrice", func(r *CancelReplaceRequest) {
			r.Type, r.TimeInForce, r.Quantity, r.Price = OrderTypeStopLossLimit, "GTC", "1", "100"
		}},
		{"TAKE_PROFIT_LIMIT without stopPrice", func(r *CancelReplaceRequest) {
			r.Type, r.TimeInForce, r.Quantity, r.Price = OrderTypeTakeProfitLimit, "GTC", "1", "100"
		}},
		// cancelReplaceQuery 는 icebergQty 를 전송하므로 /api/v3/order 와 같은 GTC 규칙이 필요합니다.
		{"icebergQty without GTC", func(r *CancelReplaceRequest) {
			r.TimeInForce, r.Quantity, r.Price = "IOC", "1", "100"
			r.IcebergQty = "0.5"
		}},
	}

	for _, tc := range missing {
		t.Run(tc.name, func(t *testing.T) {
			r := base()
			tc.mutate(r)
			if err := validateCancelReplace(r); err == nil {
				t.Fatal("err = nil, want the missing mandatory parameter rejected locally")
			}
		})
	}
}

// TestValidateCancelReplace_AcceptsDocumentedShapes 는 유효한 cancelReplace 요청이
// 새 검증에 막히지 않는지 확인합니다.
func TestValidateCancelReplace_AcceptsDocumentedShapes(t *testing.T) {
	legal := []struct {
		name string
		req  *CancelReplaceRequest
	}{
		{"LIMIT", &CancelReplaceRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeLimit,
			CancelReplaceMode: "STOP_ON_FAILURE", CancelOrderID: 1,
			TimeInForce: "GTC", Quantity: "1", Price: "100"}},
		{"MARKET with quoteOrderQty", &CancelReplaceRequest{
			Symbol: "BTCUSDT", Side: SideBuy, Type: OrderTypeMarket,
			CancelReplaceMode: "STOP_ON_FAILURE", CancelOrigClientOrderID: "abc",
			QuoteOrderQty: "100"}},
		{"STOP_LOSS with stopPrice", &CancelReplaceRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeStopLoss,
			CancelReplaceMode: "ALLOW_FAILURE", CancelOrderID: 1,
			Quantity: "1", StopPrice: "90"}},
		{"TAKE_PROFIT_LIMIT with stopPrice", &CancelReplaceRequest{
			Symbol: "BTCUSDT", Side: SideSell, Type: OrderTypeTakeProfitLimit,
			CancelReplaceMode: "STOP_ON_FAILURE", CancelOrderID: 1,
			TimeInForce: "GTC", Quantity: "1", Price: "110", StopPrice: "110"}},
	}

	for _, tc := range legal {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateCancelReplace(tc.req); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
