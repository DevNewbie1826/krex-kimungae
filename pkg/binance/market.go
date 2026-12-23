package binance

import (
	"context"
	"encoding/json"
	"net/http"
)

// 거래 상태 상수 (exchangeInfo symbols[].status)
const (
	SymbolStatusTrading    = "TRADING"     // 거래 중
	SymbolStatusHalt       = "HALT"        // 거래 정지
	SymbolStatusBreak      = "BREAK"       // 거래 중단
	SymbolStatusPreTrading = "PRE_TRADING" // 사전 거래
)

// SymbolFilter 는 거래 규칙 필터입니다. (예: PRICE_FILTER, LOT_SIZE, NOTIONAL)
// filterType 에 따라 아래 필드 중 일부만 채워집니다.
type SymbolFilter struct {
	FilterType       string `json:"filterType"`       // 필터 종류
	MinPrice         string `json:"minPrice"`         // 최소 주문 단가 (PRICE_FILTER)
	MaxPrice         string `json:"maxPrice"`         // 최대 주문 단가 (PRICE_FILTER)
	TickSize         string `json:"tickSize"`         // 호가 단위 (PRICE_FILTER)
	MinQty           string `json:"minQty"`           // 최소 주문 수량 (LOT_SIZE)
	MaxQty           string `json:"maxQty"`           // 최대 주문 수량 (LOT_SIZE)
	StepSize         string `json:"stepSize"`         // 수량 단위 (LOT_SIZE)
	MinNotional      string `json:"minNotional"`      // 최소 주문 금액 (NOTIONAL)
	ApplyMinToMarket bool   `json:"applyMinToMarket"` // 시장가에도 최소 금액 적용 여부 (NOTIONAL)
	MaxNotional      string `json:"maxNotional"`      // 최대 주문 금액 (NOTIONAL)
	ApplyMaxToMarket bool   `json:"applyMaxToMarket"` // 시장가에도 최대 금액 적용 여부 (NOTIONAL)
	AvgPriceMins     int    `json:"avgPriceMins"`     // 평균가 산정 시간 (분, NOTIONAL)
}

// SymbolInfo 는 거래 페어(심볼) 정보입니다. (GET /api/v3/exchangeInfo)
// Upbit 의 TradingPair 에 대응하며, 마켓 코드 대신 symbol/baseAsset/quoteAsset 을 사용합니다.
type SymbolInfo struct {
	Symbol                     string         `json:"symbol"`                     // 심볼 (예: BTCUSDT)
	Status                     string         `json:"status"`                     // 거래 상태
	BaseAsset                  string         `json:"baseAsset"`                  // 기준 자산 (예: BTC)
	BaseAssetPrecision         int            `json:"baseAssetPrecision"`         // 기준 자산 소수점 자릿수
	QuoteAsset                 string         `json:"quoteAsset"`                 // 호가 자산 (예: USDT)
	QuoteAssetPrecision        int            `json:"quoteAssetPrecision"`        // 호가 자산 소수점 자릿수
	OrderTypes                 []string       `json:"orderTypes"`                 // 지원 주문 유형
	IcebergAllowed             bool           `json:"icebergAllowed"`             // 아이스버그 주문 지원 여부
	OCOAllowed                 bool           `json:"ocoAllowed"`                 // OCO 주문 지원 여부
	QuoteOrderQtyMarketAllowed bool           `json:"quoteOrderQtyMarketAllowed"` // 시장가 quoteOrderQty 지원 여부
	IsSpotTradingAllowed       bool           `json:"isSpotTradingAllowed"`       // 현물 거래 가능 여부
	IsMarginTradingAllowed     bool           `json:"isMarginTradingAllowed"`     // 마진 거래 가능 여부
	Filters                    []SymbolFilter `json:"filters"`                    // 거래 규칙 필터
	Permissions                []string       `json:"permissions"`                // 심볼 권한 (Binance 가 더 이상 채우지 않음: 빈 배열)
	PermissionSets             [][]string     `json:"permissionSets"`             // 실제 권한 집합 (예: [["SPOT","MARGIN","TRD_GRP_004"...]])
}

// ListTradingPairsRequest 는 페어 목록 조회 파라미터입니다.
// symbol/symbols/permissions/symbolStatus 는 Binance 규칙상 일부 조합이 제한됩니다.
type ListTradingPairsRequest struct {
	Symbol       string   `json:"symbol"`       // 단일 심볼 조회
	Symbols      []string `json:"symbols"`      // 여러 심볼 조회
	Permissions  []string `json:"permissions"`  // 권한 필터 (예: SPOT)
	SymbolStatus string   `json:"symbolStatus"` // 상태 필터
}

// RateLimit 은 요청 제한 정보입니다.
type RateLimit struct {
	RateLimitType string `json:"rateLimitType"` // 제한 종류 (REQUEST_WEIGHT 등)
	Interval      string `json:"interval"`      // 제한 구간 단위
	IntervalNum   int    `json:"intervalNum"`   // 구간 값
	Limit         int    `json:"limit"`         // 허용 횟수
}

// ExchangeInfo 는 exchangeInfo 전체 응답입니다.
type ExchangeInfo struct {
	Timezone        string         `json:"timezone"`        // 서버 타임존
	ServerTime      int64          `json:"serverTime"`      // 서버 시각 (ms)
	RateLimits      []RateLimit    `json:"rateLimits"`      // 요청 제한 정보
	ExchangeFilters []SymbolFilter `json:"exchangeFilters"` // 거래소 단위 필터
	Symbols         []SymbolInfo   `json:"symbols"`         // 심볼 목록
}

// ListTradingPairs 는 거래 페어(심볼) 목록과 거래 규칙을 조회합니다. (GET /api/v3/exchangeInfo)
// 요청 가중치: 20.
func (c *Client) ListTradingPairs(ctx context.Context, req *ListTradingPairsRequest) ([]SymbolInfo, error) {
	info, err := c.GetExchangeInfo(ctx, req)
	if err != nil {
		return nil, err
	}

	return info.Symbols, nil
}

// GetExchangeInfo 는 exchangeInfo 전체 응답(요청 제한, 거래소 필터 포함)을 조회합니다.
func (c *Client) GetExchangeInfo(ctx context.Context, req *ListTradingPairsRequest) (*ExchangeInfo, error) {
	query, err := exchangeInfoQuery(req)
	if err != nil {
		return nil, err
	}

	var info ExchangeInfo
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/exchangeInfo", query, &info); err != nil {
		return nil, err
	}

	return &info, nil
}

func exchangeInfoQuery(req *ListTradingPairsRequest) (map[string]any, error) {
	query := map[string]any{}
	if req == nil {
		return query, nil
	}
	if err := validateExchangeInfoQuery(req); err != nil {
		return nil, err
	}
	if req.Symbol != "" {
		query["symbol"] = req.Symbol
	}
	if len(req.Symbols) > 0 {
		query["symbols"] = jsonArrayParam(req.Symbols)
	}
	if len(req.Permissions) > 0 {
		query["permissions"] = jsonArrayParam(req.Permissions)
	}
	if req.SymbolStatus != "" {
		query["symbolStatus"] = req.SymbolStatus
	}
	return query, nil
}

// validateExchangeInfoQuery 는 서버가 거부하는 파라미터 조합을 미리 걸러냅니다.
// (rest-api.md: symbolStatus/permissions 는 symbols·symbol 과 함께 쓸 수 없습니다.)
func validateExchangeInfoQuery(req *ListTradingPairsRequest) error {
	if len(req.Symbols) > 0 {
		if req.Symbol != "" {
			return errExclusive("symbol", "symbols")
		}
		if req.SymbolStatus != "" {
			return errExclusive("symbols", "symbolStatus")
		}
		if len(req.Permissions) > 0 {
			return errExclusive("symbols", "permissions")
		}
		return nil
	}

	if req.Symbol != "" {
		if req.SymbolStatus != "" {
			return errExclusive("symbol", "symbolStatus")
		}
		if len(req.Permissions) > 0 {
			return errExclusive("symbol", "permissions")
		}
	}

	return nil
}

// jsonArrayParam 은 Binance 배열 파라미터를 ["A","B"] 형태의 JSON 문자열로 만듭니다.
// Binance 는 이 형태만 허용하며, 값은 URL 인코딩되어 전송됩니다.
func jsonArrayParam(values []string) string {
	data, _ := json.Marshal(values)
	return string(data)
}

// SymbolRules 는 주문 생성에 필요한 최소 거래 규칙입니다.
type SymbolRules struct {
	Symbol         string `json:"symbol"`         // 심볼
	Status         string `json:"status"`         // 거래 상태
	BaseAsset      string `json:"baseAsset"`      // 기준 자산
	QuoteAsset     string `json:"quoteAsset"`     // 호가 자산
	TickSize       string `json:"tickSize"`       // 가격 단위 (PRICE_FILTER)
	MinPrice       string `json:"minPrice"`       // 최소 가격 (PRICE_FILTER)
	MaxPrice       string `json:"maxPrice"`       // 최대 가격 (PRICE_FILTER)
	StepSize       string `json:"stepSize"`       // 수량 단위 (LOT_SIZE)
	MinQty         string `json:"minQty"`         // 최소 수량 (LOT_SIZE)
	MaxQty         string `json:"maxQty"`         // 최대 수량 (LOT_SIZE)
	MinNotional    string `json:"minNotional"`    // 최소 주문 금액 (NOTIONAL)
	MarketStepSize string `json:"marketStepSize"` // 시장가 수량 단위 (MARKET_LOT_SIZE)
	MarketMinQty   string `json:"marketMinQty"`   // 시장가 최소 주문 수량 (MARKET_LOT_SIZE)
	MarketMaxQty   string `json:"marketMaxQty"`   // 시장가 최대 주문 수량 (MARKET_LOT_SIZE)
}

// ListSymbolRules 는 심볼별 주문 규칙(tickSize/stepSize/minNotional)을 조회합니다.
// Upbit 의 ListOrderbookInstruments 에 대응하는 Binance 방식입니다.
func (c *Client) ListSymbolRules(ctx context.Context, symbols []string) ([]SymbolRules, error) {
	if len(symbols) == 0 {
		return nil, errMissing("symbols")
	}

	infos, err := c.ListTradingPairs(ctx, &ListTradingPairsRequest{Symbols: symbols})
	if err != nil {
		return nil, err
	}

	rules := make([]SymbolRules, 0, len(infos))
	for _, info := range infos {
		rule := SymbolRules{
			Symbol:     info.Symbol,
			Status:     info.Status,
			BaseAsset:  info.BaseAsset,
			QuoteAsset: info.QuoteAsset,
		}
		for _, f := range info.Filters {
			switch f.FilterType {
			case "PRICE_FILTER":
				rule.TickSize, rule.MinPrice, rule.MaxPrice = f.TickSize, f.MinPrice, f.MaxPrice
			case "LOT_SIZE":
				rule.StepSize, rule.MinQty, rule.MaxQty = f.StepSize, f.MinQty, f.MaxQty
			case "MARKET_LOT_SIZE":
				rule.MarketStepSize, rule.MarketMinQty, rule.MarketMaxQty = f.StepSize, f.MinQty, f.MaxQty
			case "NOTIONAL":
				rule.MinNotional = f.MinNotional
			}
		}
		rules = append(rules, rule)
	}

	return rules, nil
}

// Ticker 는 24시간 가격 변동 통계입니다. (GET /api/v3/ticker/24hr)
// Upbit 의 Ticker 와 같은 의미이며, 가격 필드는 정밀도 보존을 위해 문자열입니다.
type Ticker struct {
	Symbol             string `json:"symbol"`             // 심볼
	PriceChange        string `json:"priceChange"`        // 가격 변동 (절대값)
	PriceChangePercent string `json:"priceChangePercent"` // 가격 변동률 (%)
	WeightedAvgPrice   string `json:"weightedAvgPrice"`   // 가중 평균가
	PrevClosePrice     string `json:"prevClosePrice"`     // 전일 종가
	LastPrice          string `json:"lastPrice"`          // 최근 체결가
	LastQty            string `json:"lastQty"`            // 최근 체결 수량
	BidPrice           string `json:"bidPrice"`           // 최우선 매수 호가
	BidQty             string `json:"bidQty"`             // 최우선 매수 잔량
	AskPrice           string `json:"askPrice"`           // 최우선 매도 호가
	AskQty             string `json:"askQty"`             // 최우선 매도 잔량
	OpenPrice          string `json:"openPrice"`          // 구간 시가
	HighPrice          string `json:"highPrice"`          // 구간 고가
	LowPrice           string `json:"lowPrice"`           // 구간 저가
	Volume             string `json:"volume"`             // 기준 자산 거래량
	QuoteVolume        string `json:"quoteVolume"`        // 호가 자산 거래량
	OpenTime           int64  `json:"openTime"`           // 구간 시작 시각 (ms)
	CloseTime          int64  `json:"closeTime"`          // 구간 종료 시각 (ms)
	FirstID            int64  `json:"firstId"`            // 구간 첫 체결 ID
	LastID             int64  `json:"lastId"`             // 구간 마지막 체결 ID
	Count              int64  `json:"count"`              // 체결 건수
}

// ListTickersRequest 는 24시간 통계 조회 파라미터입니다.
type ListTickersRequest struct {
	Symbol  string   `json:"symbol"`  // 단일 심볼
	Symbols []string `json:"symbols"` // 여러 심볼 (최대 100)
}

// ListTickers 는 24시간 가격 변동 통계를 조회합니다. (GET /api/v3/ticker/24hr)
// 단일 심볼 요청 시 Binance 는 객체를 반환하므로, 배열로 정규화해 돌려줍니다.
// 요청 가중치: 심볼 1개 = 2, 21~100개 = 40, 생략/101개 이상 = 80.
func (c *Client) ListTickers(ctx context.Context, req *ListTickersRequest) ([]Ticker, error) {
	query, err := tickerQuery(req)
	if err != nil {
		return nil, err
	}

	var tickers tickerList
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/ticker/24hr", query, &tickers); err != nil {
		return nil, err
	}

	return tickers, nil
}

// tickerList 는 단일 객체/배열 응답을 모두 수용합니다.
type tickerList []Ticker

func (l *tickerList) UnmarshalJSON(data []byte) error {
	trimmed := trimJSON(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		*l = nil
		return nil
	}
	if trimmed[0] == '[' {
		var many []Ticker
		if err := json.Unmarshal(trimmed, &many); err != nil {
			return err
		}
		*l = many
		return nil
	}

	var one Ticker
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return err
	}
	*l = []Ticker{one}
	return nil
}

func tickerQuery(req *ListTickersRequest) (map[string]any, error) {
	query := map[string]any{}
	if req == nil {
		return query, nil
	}
	if req.Symbol != "" && len(req.Symbols) > 0 {
		// 서버는 이 조합을 -1128 로 거부합니다.
		return nil, errExclusive("symbol", "symbols")
	}
	if req.Symbol != "" {
		query["symbol"] = req.Symbol
	}
	if len(req.Symbols) > 0 {
		query["symbols"] = jsonArrayParam(req.Symbols)
	}
	return query, nil
}

// PriceTicker 는 심볼별 최근 체결가입니다. (GET /api/v3/ticker/price)
type PriceTicker struct {
	Symbol string `json:"symbol"` // 심볼
	Price  string `json:"price"`  // 최근 체결가
}

// ListPrices 는 심볼별 최근 체결가를 조회합니다. (GET /api/v3/ticker/price)
// Symbol/Symbols 를 모두 비우면 전체 심볼을 반환합니다.
func (c *Client) ListPrices(ctx context.Context, req *ListTickersRequest) ([]PriceTicker, error) {
	query, err := tickerQuery(req)
	if err != nil {
		return nil, err
	}

	var prices priceTickerList
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/ticker/price", query, &prices); err != nil {
		return nil, err
	}

	return prices, nil
}

// priceTickerList 는 단일 객체/배열 응답을 모두 수용합니다.
type priceTickerList []PriceTicker

func (l *priceTickerList) UnmarshalJSON(data []byte) error {
	trimmed := trimJSON(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		*l = nil
		return nil
	}
	if trimmed[0] == '[' {
		var many []PriceTicker
		if err := json.Unmarshal(trimmed, &many); err != nil {
			return err
		}
		*l = many
		return nil
	}

	var one PriceTicker
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return err
	}
	*l = []PriceTicker{one}
	return nil
}

// OrderbookEntry 는 호가 한 단계입니다. Binance 는 [가격, 잔량] 2원소 배열로 응답합니다.
type OrderbookEntry struct {
	Price    string `json:"price"`    // 가격
	Quantity string `json:"quantity"` // 잔량
}

func (e *OrderbookEntry) UnmarshalJSON(data []byte) error {
	var pair []string
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	if len(pair) != 2 {
		return errOrderbookEntry
	}

	e.Price = pair[0]
	e.Quantity = pair[1]
	return nil
}

// Orderbook 은 호가 정보입니다. (GET /api/v3/depth)
// Binance 응답에는 심볼이 없으므로 요청 심볼을 되돌려 담습니다.
type Orderbook struct {
	Symbol       string           `json:"symbol"`       // 요청 심볼
	LastUpdateID int64            `json:"lastUpdateId"` // 최종 갱신 ID
	Bids         []OrderbookEntry `json:"bids"`         // 매수 호가 (높은 가격순)
	Asks         []OrderbookEntry `json:"asks"`         // 매도 호가 (낮은 가격순)
}

// ListOrderbooksRequest 는 호가 조회 파라미터입니다.
// Binance /api/v3/depth 는 심볼 1개만 받으므로, Symbols 는 심볼 수만큼 요청합니다.
type ListOrderbooksRequest struct {
	Symbols []string `json:"symbols"` // 조회할 심볼 목록 (필수)
	Limit   int      `json:"limit"`   // 호가 단계 수 (기본 100, 최대 5000)
}

// ListOrderbooks 는 심볼별 호가 정보를 조회합니다. (GET /api/v3/depth)
// 요청 가중치: limit 1~100 = 5, 101~500 = 25, 501~1000 = 50, 1001~5000 = 250 (심볼마다 부과).
func (c *Client) ListOrderbooks(ctx context.Context, req *ListOrderbooksRequest) ([]Orderbook, error) {
	if req == nil || len(req.Symbols) == 0 {
		return nil, errMissing("symbols")
	}

	orderbooks := make([]Orderbook, 0, len(req.Symbols))
	for _, symbol := range req.Symbols {
		query := map[string]any{"symbol": symbol}
		if req.Limit > 0 {
			query["limit"] = req.Limit
		}

		var orderbook Orderbook
		if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/depth", query, &orderbook); err != nil {
			return nil, err
		}
		orderbook.Symbol = symbol
		orderbooks = append(orderbooks, orderbook)
	}

	return orderbooks, nil
}

// Trade 는 체결 한 건입니다. (GET /api/v3/trades)
type Trade struct {
	ID           int64  `json:"id"`           // 체결 ID
	Price        string `json:"price"`        // 체결 가격
	Qty          string `json:"qty"`          // 체결 수량
	QuoteQty     string `json:"quoteQty"`     // 체결 금액
	Time         int64  `json:"time"`         // 체결 시각 (ms)
	IsBuyerMaker bool   `json:"isBuyerMaker"` // 매수자가 메이커인지 여부 (true = 매도 체결)
	IsBestMatch  bool   `json:"isBestMatch"`  // 최적 매칭 여부
}

// RecentTradesHistoryRequest 는 최근 체결 내역 조회 파라미터입니다.
type RecentTradesHistoryRequest struct {
	Symbol string `json:"symbol"` // 심볼 (필수)
	Limit  int    `json:"limit"`  // 개수 (기본 500, 최대 1000)
}

// RecentTradesHistory 는 최근 체결 내역을 조회합니다. (GET /api/v3/trades)
// 요청 가중치: 25.
func (c *Client) RecentTradesHistory(ctx context.Context, req *RecentTradesHistoryRequest) ([]Trade, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	query := map[string]any{"symbol": req.Symbol}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}

	var trades []Trade
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/trades", query, &trades); err != nil {
		return nil, err
	}

	return trades, nil
}

// AvgPrice 는 현재 평균가입니다. (GET /api/v3/avgPrice)
type AvgPrice struct {
	Mins      int    `json:"mins"`      // 평균가 산정 구간 (분)
	Price     string `json:"price"`     // 평균가
	CloseTime int64  `json:"closeTime"` // 응답 마감 시각 (ms)
}

// GetAvgPrice 는 심볼의 현재 평균가를 조회합니다. (GET /api/v3/avgPrice)
// Upbit 에는 없는 Binance 전용 엔드포인트입니다. 요청 가중치: 2.
func (c *Client) GetAvgPrice(ctx context.Context, symbol string) (*AvgPrice, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}

	var avg AvgPrice
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/avgPrice", map[string]any{"symbol": symbol}, &avg); err != nil {
		return nil, err
	}

	return &avg, nil
}

// trimJSON 은 선행/후행 공백을 제거합니다.
func trimJSON(data []byte) []byte {
	start := 0
	for start < len(data) && (data[start] == ' ' || data[start] == '\t' || data[start] == '\n' || data[start] == '\r') {
		start++
	}
	end := len(data)
	for end > start && (data[end-1] == ' ' || data[end-1] == '\t' || data[end-1] == '\n' || data[end-1] == '\r') {
		end--
	}
	return data[start:end]
}
