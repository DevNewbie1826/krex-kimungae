package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// MarketEvent 종목 경보 정보
type MarketEvent struct {
	Warning bool            `json:"warning"` // 유의종목 지정 여부
	Caution map[string]bool `json:"caution"` // 주의종목 정보
}

// TradingPair 거래 페어 정보
type TradingPair struct {
	Market      string       `json:"market"`       // 페어(거래쌍)의 코드
	KoreanName  string       `json:"korean_name"`  // 디지털 자산의 한글명
	EnglishName string       `json:"english_name"` // 디지털 자산의 영문명
	MarketEvent *MarketEvent `json:"market_event"` // 종목 경보 정보
}

// ListTradingPairsRequest 페어 목록 조회 요청 파라미터
type ListTradingPairsRequest struct {
	IsDetails bool `json:"is_details"` // 상세 정보를 포함한 조회 여부
}

// ListTradingPairs 페어 목록 조회 (GET /v1/market/all)
func (c *Client) ListTradingPairs(ctx context.Context, req *ListTradingPairsRequest) ([]TradingPair, error) {
	var query map[string]any
	if req != nil && req.IsDetails {
		query = map[string]any{"is_details": true}
	}

	var pairs []TradingPair
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/market/all", query, &pairs)
	return pairs, err
}

// Ticker 현재가 정보
type Ticker struct {
	Market             string  `json:"market"`                // 페어(거래쌍)의 코드
	TradeDate          string  `json:"trade_date"`            // 최근 체결 일자 (UTC 기준)
	TradeTime          string  `json:"trade_time"`            // 최근 체결 시각 (UTC 기준)
	TradeDateKst       string  `json:"trade_date_kst"`        // 최근 체결 일자 (KST 기준)
	TradeTimeKst       string  `json:"trade_time_kst"`        // 최근 체결 시각 (KST 기준)
	TradeTimestamp     int64   `json:"trade_timestamp"`       // 체결 시각의 밀리초단위 타임스탬프
	OpeningPrice       float64 `json:"opening_price"`         // 시가
	HighPrice          float64 `json:"high_price"`            // 고가
	LowPrice           float64 `json:"low_price"`             // 저가
	TradePrice         float64 `json:"trade_price"`           // 종가
	PrevClosingPrice   float64 `json:"prev_closing_price"`    // 전일 종가 (UTC 0시 기준)
	Change             string  `json:"change"`                // 가격 변동 상태 (EVEN, RISE, FALL)
	ChangePrice        float64 `json:"change_price"`          // 전일 종가 대비 가격 변화(절대값)
	ChangeRate         float64 `json:"change_rate"`           // 전일 종가 대비 가격 변화율(절대값)
	SignedChangePrice  float64 `json:"signed_change_price"`   // 전일 종가 대비 가격 변화(부호 포함)
	SignedChangeRate   float64 `json:"signed_change_rate"`    // 전일 종가 대비 가격 변화율(부호 포함)
	TradeVolume        float64 `json:"trade_volume"`          // 최근 거래 수량
	AccTradePrice      float64 `json:"acc_trade_price"`       // 누적 거래 금액 (UTC 0시 기준)
	AccTradePrice24h   float64 `json:"acc_trade_price_24h"`   // 24시간 누적 거래 금액
	AccTradeVolume     float64 `json:"acc_trade_volume"`      // 누적 거래량 (UTC 0시 기준)
	AccTradeVolume24h  float64 `json:"acc_trade_volume_24h"`  // 24시간 누적 거래량
	Highest52WeekPrice float64 `json:"highest_52_week_price"` // 52주 신고가
	Highest52WeekDate  string  `json:"highest_52_week_date"`  // 52주 신고가 달성일
	Lowest52WeekPrice  float64 `json:"lowest_52_week_price"`  // 52주 신저가
	Lowest52WeekDate   string  `json:"lowest_52_week_date"`   // 52주 신저가 달성일
	Timestamp          int64   `json:"timestamp"`             // 현재가 정보가 반영된 시각의 타임스탬프(ms)
}

// ListTickersRequest 페어 단위 현재가 조회 요청 파라미터
type ListTickersRequest struct {
	Markets string `json:"markets"` // 조회할 페어(거래쌍) 목록 (쉼표로 구분)
}

// ListTickers 페어 단위 현재가 조회 (GET /v1/ticker)
func (c *Client) ListTickers(ctx context.Context, req *ListTickersRequest) ([]Ticker, error) {
	if req == nil || req.Markets == "" {
		return nil, fmt.Errorf("markets 파라미터는 필수입니다")
	}

	query := map[string]any{"markets": req.Markets}

	var tickers []Ticker
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/ticker", query, &tickers)
	return tickers, err
}

// ListQuoteTickersRequest 마켓 단위 현재가 조회 요청 파라미터
type ListQuoteTickersRequest struct {
	QuoteCurrencies string `json:"quote_currencies"` // 조회할 마켓의 통화 코드 목록 (쉼표로 구분)
}

// ListQuoteTickers 마켓 단위 현재가 조회 (GET /v1/ticker/all)
func (c *Client) ListQuoteTickers(ctx context.Context, req *ListQuoteTickersRequest) ([]Ticker, error) {
	if req == nil || req.QuoteCurrencies == "" {
		return nil, fmt.Errorf("quote_currencies 파라미터는 필수입니다")
	}

	query := map[string]any{"quote_currencies": req.QuoteCurrencies}

	var tickers []Ticker
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/ticker/all", query, &tickers)
	return tickers, err
}

// OrderbookUnit 호가 정보 단위
type OrderbookUnit struct {
	AskPrice float64 `json:"ask_price"` // 매도 호가
	BidPrice float64 `json:"bid_price"` // 매수 호가
	AskSize  float64 `json:"ask_size"`  // 매도 잔량
	BidSize  float64 `json:"bid_size"`  // 매수 잔량
}

// Orderbook 호가 정보
type Orderbook struct {
	Market         string          `json:"market"`          // 페어(거래쌍)의 코드
	Timestamp      int64           `json:"timestamp"`       // 조회 요청 시각의 타임스탬프 (ms)
	TotalAskSize   float64         `json:"total_ask_size"`  // 전체 매도 잔량 합계
	TotalBidSize   float64         `json:"total_bid_size"`  // 전체 매수 잔량 합계
	OrderbookUnits []OrderbookUnit `json:"orderbook_units"` // 호가 정보 목록
	Level          float64         `json:"level"`           // 호가가 적용된 가격 단위
}

// ListOrderbooksRequest 호가 조회 요청 파라미터
type ListOrderbooksRequest struct {
	Markets string `json:"markets"` // 조회할 페어(거래쌍) 목록 (쉼표로 구분, 필수)
	Level   string `json:"level"`   // 호가 모아보기 단위 (선택)
	Count   int    `json:"count"`   // 조회할 호가 쌍의 개수 (선택, 기본값 30)
}

// ListOrderbooks 호가 조회 (GET /v1/orderbook)
func (c *Client) ListOrderbooks(ctx context.Context, req *ListOrderbooksRequest) ([]Orderbook, error) {
	if req == nil || req.Markets == "" {
		return nil, fmt.Errorf("markets 파라미터는 필수입니다")
	}

	query := map[string]any{
		"markets": req.Markets,
	}
	if req.Level != "" {
		query["level"] = req.Level
	}
	if req.Count > 0 {
		query["count"] = req.Count
	}

	var orderbooks []Orderbook
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/orderbook", query, &orderbooks)
	return orderbooks, err
}

// OrderbookInstrument 호가 정책 정보
type OrderbookInstrument struct {
	Market          string   `json:"market"`           // 페어(거래쌍)의 코드
	QuoteCurrency   string   `json:"quote_currency"`   // 마켓 통화 코드 (KRW, BTC, USDT)
	TickSize        string   `json:"tick_size"`        // 호가 단위
	SupportedLevels []string `json:"supported_levels"` // 지원하는 호가 모아보기 단위
}

// ListOrderbookInstrumentsRequest 호가 정책 조회 요청 파라미터
type ListOrderbookInstrumentsRequest struct {
	Markets string `json:"markets"` // 조회할 페어(거래쌍) 목록 (쉼표로 구분, 필수)
}

// ListOrderbookInstruments 호가 정책 조회 (GET /v1/orderbook/instruments)
func (c *Client) ListOrderbookInstruments(ctx context.Context, req *ListOrderbookInstrumentsRequest) ([]OrderbookInstrument, error) {
	if req == nil || req.Markets == "" {
		return nil, fmt.Errorf("markets 파라미터는 필수입니다")
	}

	query := map[string]any{"markets": req.Markets}

	var instruments []OrderbookInstrument
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/orderbook/instruments", query, &instruments)
	return instruments, err
}

// Trade 체결 내역
type Trade struct {
	Market           string  `json:"market"`             // 페어(거래쌍)의 코드
	TradeDateUtc     string  `json:"trade_date_utc"`     // 체결 일자 (UTC 기준)
	TradeTimeUtc     string  `json:"trade_time_utc"`     // 체결 시각 (UTC 기준)
	Timestamp        int64   `json:"timestamp"`          // 체결 시각의 밀리초단위 타임스탬프
	TradePrice       float64 `json:"trade_price"`        // 체결 가격
	TradeVolume      float64 `json:"trade_volume"`       // 체결 수량
	PrevClosingPrice float64 `json:"prev_closing_price"` // 전일 종가 (UTC 0시 기준)
	ChangePrice      float64 `json:"change_price"`       // 전일 종가 대비 가격 변화
	AskBid           string  `json:"ask_bid"`            // 매수/매도 주문 구분 (ASK, BID)
	SequentialId     int64   `json:"sequential_id"`      // 체결의 유일 식별자
}

// RecentTradesHistoryRequest 최근 체결 내역 조회 요청 파라미터
type RecentTradesHistoryRequest struct {
	Market  string `json:"market"`   // 조회할 페어(거래쌍, 필수)
	To      string `json:"to"`       // 조회 기간의 종료 시각 (UTC, 선택)
	Count   int    `json:"count"`    // 조회할 체결 내역 개수 (최대 500, 선택)
	Cursor  string `json:"cursor"`   // 페이지네이션 커서 (선택)
	DaysAgo int    `json:"days_ago"` // 조회 대상 일자 offset (1~7, 선택)
}

// RecentTradesHistory 최근 체결 내역 조회 (GET /v1/trades/ticks)
func (c *Client) RecentTradesHistory(ctx context.Context, req *RecentTradesHistoryRequest) ([]Trade, error) {
	if req == nil || req.Market == "" {
		return nil, fmt.Errorf("market 파라미터는 필수입니다")
	}

	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = req.Count
	}
	if req.Cursor != "" {
		query["cursor"] = req.Cursor
	}
	if req.DaysAgo > 0 {
		query["days_ago"] = req.DaysAgo
	}

	var trades []Trade
	err := c.DoQuery(ctx, http.MethodGet, false, "/v1/trades/ticks", query, &trades)
	return trades, err
}
