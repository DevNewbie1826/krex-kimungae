package bithumb

import (
	"context"
	"net/http"
	"strconv"
)

// DailyCandle 일 캔들
type DailyCandle struct {
	Market               string  `json:"market"`                  // 마켓 ID
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 기준 시각 (UTC)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 기준 시각 (KST)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 타임스탬프
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 누적 체결 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 누적 체결량
	PrevClosingPrice     float64 `json:"prev_closing_price"`      // 전일 종가
	ChangePrice          float64 `json:"change_price"`            // 전일 대비 변동 가격
	ChangeRate           float64 `json:"change_rate"`             // 전일 대비 변동률
	ConvertedTradePrice  float64 `json:"converted_trade_price"`   // 종가 환산 가격 (convertingPriceUnit 옵션 사용 시)
}

// DailyCandleResponse 일 캔들 응답
type DailyCandleResponse []DailyCandle

// DailyCandlesRequest 일 캔들 요청
type DailyCandlesRequest struct {
	Market              string // 마켓 코드 (ex. KRW-BTC)
	To                  string // 마지막 캔들 시각 (exclusive)
	Count               int    // 캔들 개수(최대 200개까지 요청 가능)
	ConvertingPriceUnit string // 종가 환산 화폐 단위
}

// DailyCandles 일(Day) 캔들 (GET /v1/candles/days)
func (c *Client) DailyCandles(ctx context.Context, req DailyCandlesRequest) (DailyCandleResponse, error) {
	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = strconv.Itoa(req.Count)
	}
	if req.ConvertingPriceUnit != "" {
		query["convertingPriceUnit"] = req.ConvertingPriceUnit
	}

	var result DailyCandleResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/days", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// MinuteCandle 분 캔들
type MinuteCandle struct {
	Market               string  `json:"market"`                  // 마켓 ID
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 기준 시각 (UTC)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 기준 시각 (KST)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 타임스탬프
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 누적 체결 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 누적 체결량
	Unit                 int     `json:"unit"`                    // 분 단위
}

// MinuteCandleResponse 분 캔들 응답
type MinuteCandleResponse []MinuteCandle

// MinuteCandlesRequest 분 캔들 요청
type MinuteCandlesRequest struct {
	Unit   int    // 분 단위. 가능한 값 : 1, 3, 5, 10, 15, 30, 60, 240
	Market string // 마켓 코드 (ex. KRW-BTC)
	To     string // 마지막 캔들 시각 (exclusive)
	Count  int    // 캔들 개수(최대 200개까지 요청 가능)
}

// MinuteCandles 분(Minute) 캔들 (GET /v1/candles/minutes/{unit})
func (c *Client) MinuteCandles(ctx context.Context, req MinuteCandlesRequest) (MinuteCandleResponse, error) {
	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = strconv.Itoa(req.Count)
	}

	path := "/v1/candles/minutes/" + strconv.Itoa(req.Unit)

	var result MinuteCandleResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, path, query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// WeeklyCandle 주 캔들
type WeeklyCandle struct {
	Market               string  `json:"market"`                  // 마켓 ID
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 기준 시각 (UTC)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 기준 시각 (KST)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 타임스탬프
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 누적 체결 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 누적 체결량
	FirstDayOfPeriod     string  `json:"first_day_of_period"`     // 기간의 시작일
}

// WeeklyCandleResponse 주 캔들 응답
type WeeklyCandleResponse []WeeklyCandle

// WeeklyCandlesRequest 주 캔들 요청
type WeeklyCandlesRequest struct {
	Market string // 마켓 코드 (ex. KRW-BTC)
	To     string // 마지막 캔들 시각 (exclusive)
	Count  int    // 캔들 개수(최대 200개까지 요청 가능)
}

// WeeklyCandles 주(Week) 캔들 (GET /v1/candles/weeks)
func (c *Client) WeeklyCandles(ctx context.Context, req WeeklyCandlesRequest) (WeeklyCandleResponse, error) {
	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = strconv.Itoa(req.Count)
	}

	var result WeeklyCandleResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/weeks", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// MonthlyCandle 월 캔들
type MonthlyCandle struct {
	Market               string  `json:"market"`                  // 마켓 ID
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 기준 시각 (UTC)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 기준 시각 (KST)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 타임스탬프
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 누적 체결 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 누적 체결량
	FirstDayOfPeriod     string  `json:"first_day_of_period"`     // 기간의 시작일
}

// MonthlyCandleResponse 월 캔들 응답
type MonthlyCandleResponse []MonthlyCandle

// MonthlyCandlesRequest 월 캔들 요청
type MonthlyCandlesRequest struct {
	Market string // 마켓 코드 (ex. KRW-BTC)
	To     string // 마지막 캔들 시각 (exclusive)
	Count  int    // 캔들 개수(최대 200개까지 요청 가능)
}

// MonthlyCandles 월(Month) 캔들 (GET /v1/candles/months)
func (c *Client) MonthlyCandles(ctx context.Context, req MonthlyCandlesRequest) (MonthlyCandleResponse, error) {
	query := map[string]any{
		"market": req.Market,
	}
	if req.To != "" {
		query["to"] = req.To
	}
	if req.Count > 0 {
		query["count"] = strconv.Itoa(req.Count)
	}

	var result MonthlyCandleResponse
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/months", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}
