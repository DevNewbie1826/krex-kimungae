package bithumb

import (
	"context"
	"net/http"
	"strconv"
)

// 변동 타입 상수
const (
	ChangeRise = "RISE" // 상승
	ChangeFall = "FALL" // 하락
	ChangeEven = "EVEN" // 보합
)

// 매수/매도 상수
const (
	AskBidAsk = "ASK" // 매도
	AskBidBid = "BID" // 매수
)

// VirtualAssetWarning 가상자산 경보 정보
type VirtualAssetWarning struct {
	Market      string `json:"market"`       // 마켓 ID
	WarningType string `json:"warning_type"` // 경보 유형
	WarningStep string `json:"warning_step"` // 경보 단계
	EndDate     string `json:"end_date"`     // 경보 종료일시
}

// VirtualAssetWarningResponse 경보제 응답
type VirtualAssetWarningResponse []VirtualAssetWarning

// AlertSystem 경보제 (GET /v1/market/virtual_asset_warning)
func (c *Client) AlertSystem(ctx context.Context) (VirtualAssetWarningResponse, error) {
	var result VirtualAssetWarningResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/market/virtual_asset_warning", nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Ticker 현재가 정보
type Ticker struct {
	Market             string  `json:"market"`                // 마켓 ID
	TradeDate          string  `json:"trade_date"`            // 체결 일자 (UTC)
	TradeTime          string  `json:"trade_time"`            // 체결 시각 (UTC)
	TradeDateKst       string  `json:"trade_date_kst"`        // 체결 일자 (KST)
	TradeTimeKst       string  `json:"trade_time_kst"`        // 체결 시각 (KST)
	TradeTimestamp     int     `json:"trade_timestamp"`       // 체결 타임스탬프
	OpeningPrice       float64 `json:"opening_price"`         // 시가
	HighPrice          float64 `json:"high_price"`            // 고가
	LowPrice           float64 `json:"low_price"`             // 저가
	TradePrice         float64 `json:"trade_price"`           // 현재가 (최근 체결가)
	PrevClosingPrice   float64 `json:"prev_closing_price"`    // 전일 종가
	Change             string  `json:"change"`                // 변동 타입 (RISE: 상승, FALL: 하락, EVEN: 보합)
	ChangePrice        float64 `json:"change_price"`          // 변동 가격
	ChangeRate         float64 `json:"change_rate"`           // 변동률
	SignedChangePrice  float64 `json:"signed_change_price"`   // 부호 있는 변동 가격
	SignedChangeRate   float64 `json:"signed_change_rate"`    // 부호 있는 변동률
	TradeVolume        float64 `json:"trade_volume"`          // 최근 체결량
	AccTradePrice      float64 `json:"acc_trade_price"`       // 누적 체결 금액
	AccTradePrice24h   float64 `json:"acc_trade_price_24h"`   // 24시간 누적 체결 금액
	AccTradeVolume     float64 `json:"acc_trade_volume"`      // 누적 체결량
	AccTradeVolume24h  float64 `json:"acc_trade_volume_24h"`  // 24시간 누적 체결량
	Highest52WeekPrice float64 `json:"highest_52_week_price"` // 52주 신고가
	Highest52WeekDate  string  `json:"highest_52_week_date"`  // 52주 신고가 달성일
	Lowest52WeekPrice  float64 `json:"lowest_52_week_price"`  // 52주 신저가
	Lowest52WeekDate   string  `json:"lowest_52_week_date"`   // 52주 신저가 달성일
	Timestamp          int     `json:"timestamp"`             // 타임스탬프
}

// TickerResponse 현재가 정보 응답
type TickerResponse []Ticker

// CurrentPriceInformation 현재가 정보 (GET /v1/ticker)
func (c *Client) CurrentPriceInformation(ctx context.Context, markets string) (TickerResponse, error) {
	query := map[string]any{
		"markets": markets,
	}

	var result TickerResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/ticker", query, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// OrderbookUnit 호가 단위
type OrderbookUnit struct {
	AskPrice float64 `json:"ask_price"` // 매도 가격
	BidPrice float64 `json:"bid_price"` // 매수 가격
	AskSize  float64 `json:"ask_size"`  // 매도 수량
	BidSize  float64 `json:"bid_size"`  // 매수 수량
}

// Orderbook 호가 정보
type Orderbook struct {
	Market         string          `json:"market"`          // 마켓 ID
	Timestamp      int             `json:"timestamp"`       // 타임스탬프
	TotalAskSize   float64         `json:"total_ask_size"`  // 매도 호가 총량
	TotalBidSize   float64         `json:"total_bid_size"`  // 매수 호가 총량
	OrderbookUnits []OrderbookUnit `json:"orderbook_units"` // 호가 단위 목록
}

// OrderbookResponse 호가 정보 응답
type OrderbookResponse []Orderbook

// GetOrderbookInformation 호가 정보 조회 (GET /v1/orderbook)
func (c *Client) GetOrderbookInformation(ctx context.Context, markets string) (OrderbookResponse, error) {
	query := map[string]any{
		"markets": markets,
	}

	var result OrderbookResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/orderbook", query, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// MarketInfo 마켓 정보
type MarketInfo struct {
	Market             string `json:"market"`               // 마켓 ID (예: KRW-BTC)
	KoreanName         string `json:"korean_name"`          // 한글 자산명
	EnglishName        string `json:"english_name"`         // 영문 자산명
	MarketWarning      string `json:"market_warning"`       // 유의종목 정보 (isDetails=true일 경우)
	IsTradingSuspended bool   `json:"is_trading_suspended"` // 거래 정지 여부 (isDetails=true일 경우)
}

// ListMarketCodesResponse 마켓 코드 조회 응답
type ListMarketCodesResponse []MarketInfo

// ListMarketCodes 마켓 코드 조회 (GET /v1/market/all)
func (c *Client) ListMarketCodes(ctx context.Context, isDetails bool) (ListMarketCodesResponse, error) {
	query := map[string]any{
		"isDetails": strconv.FormatBool(isDetails),
	}

	var result ListMarketCodesResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/market/all", query, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// Notice 공지사항
type Notice struct {
	Categories []string `json:"categories"`  // 카테고리 목록
	Title      string   `json:"title"`       // 공지사항 제목
	PcUrl      string   `json:"pc_url"`      // PC 버전 URL
	PublishAt  string   `json:"publish_at"`  // 발행일시
	ModifiedAt string   `json:"modified_at"` // 수정일시
}

// ListNoticesResponse 공지사항 조회 응답
type ListNoticesResponse []Notice

// ListNotices 공지사항 조회 (GET /v1/notices)
func (c *Client) ListNotices(ctx context.Context) (ListNoticesResponse, error) {
	var result ListNoticesResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/notices", nil, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// TradeTick 체결 틱 정보
type TradeTick struct {
	Market           string  `json:"market"`             // 마켓 ID
	TradeDateUtc     string  `json:"trade_date_utc"`     // 체결 일자 (UTC)
	TradeTimeUtc     string  `json:"trade_time_utc"`     // 체결 시각 (UTC)
	Timestamp        int64   `json:"timestamp"`          // 체결 타임스탬프
	TradePrice       float64 `json:"trade_price"`        // 체결 가격
	TradeVolume      float64 `json:"trade_volume"`       // 체결량
	PrevClosingPrice float64 `json:"prev_closing_price"` // 전일 종가
	ChangePrice      float64 `json:"change_price"`       // 변동 가격
	AskBid           string  `json:"ask_bid"`            // 매수/매도 (ASK: 매도, BID: 매수)
	SequentialID     int64   `json:"sequential_id"`      // 체결 고유 ID (페이지네이션 커서)
}

// RecentTradesResponse 최근 체결 내역 응답
type RecentTradesResponse []TradeTick

// RecentTradesHistoryRequest 최근 체결 내역 요청
type RecentTradesHistoryRequest struct {
	Market  string // 마켓 코드 (ex. KRW-BTC)
	To      string // 마지막 체결 시각
	Count   int    // 체결 개수(1~500)
	Cursor  string // 페이지네이션 커서 (sequentialId)
	DaysAgo int    // 최근 체결 날짜 기준 7일 이내의 이전 데이터 조회 가능
}

// RecentTradesHistory 최근 체결 내역 (GET /v1/trades/ticks)
func (c *Client) RecentTradesHistory(ctx context.Context, req RecentTradesHistoryRequest) (RecentTradesResponse, error) {
	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = strconv.Itoa(req.Count)
	}
	if req.Cursor != "" {
		query["cursor"] = req.Cursor
	}
	if req.DaysAgo > 0 {
		query["daysAgo"] = strconv.Itoa(req.DaysAgo)
	}

	var result RecentTradesResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/trades/ticks", query, &result); err != nil {
		return nil, err
	}
	return result, nil
}
