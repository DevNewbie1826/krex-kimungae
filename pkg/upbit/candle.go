package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// CandleSecond 초 캔들
type CandleSecond struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
}

// ListCandlesSecondsRequest 초 캔들 조회 요청 파라미터
type ListCandlesSecondsRequest struct {
	Market string `json:"market"` // 조회할 페어(거래쌍, 필수)
	To     string `json:"to"`     // 조회 기준 시점 (선택)
	Count  int    `json:"count"`  // 조회할 캔들 개수 (최대 200, 선택)
}

// ListCandlesSeconds 초 캔들 조회 (GET /v1/candles/seconds)
func (c *Client) ListCandlesSeconds(ctx context.Context, req *ListCandlesSecondsRequest) ([]CandleSecond, error) {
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

	var candles []CandleSecond
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/seconds", query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// CandleMinute 분 캔들
type CandleMinute struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
	Unit                 int     `json:"unit"`                    // 캔들 집계 시간 단위(분)
}

// ListCandlesMinutesRequest 분 캔들 조회 요청 파라미터
type ListCandlesMinutesRequest struct {
	Unit   int    `json:"unit"`   // 분 캔들 단위 (1, 3, 5, 10, 15, 30, 60, 240, 필수)
	Market string `json:"market"` // 조회할 페어(거래쌍, 필수)
	To     string `json:"to"`     // 조회 기간의 종료 시각 (선택)
	Count  int    `json:"count"`  // 조회할 캔들 개수 (최대 200, 선택)
}

// ListCandlesMinutes 분 캔들 조회 (GET /v1/candles/minutes/{unit})
func (c *Client) ListCandlesMinutes(ctx context.Context, req *ListCandlesMinutesRequest) ([]CandleMinute, error) {
	if req == nil || req.Market == "" {
		return nil, fmt.Errorf("market 파라미터는 필수입니다")
	}
	if req.Unit == 0 {
		return nil, fmt.Errorf("unit 파라미터는 필수입니다")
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

	path := fmt.Sprintf("/v1/candles/minutes/%d", req.Unit)

	var candles []CandleMinute
	if err := c.DoQuery(ctx, http.MethodGet, false, path, query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// CandleDay 일 캔들
type CandleDay struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
	PrevClosingPrice     float64 `json:"prev_closing_price"`      // 전일 종가 (UTC 0시 기준)
	ChangePrice          float64 `json:"change_price"`            // 전일 종가 대비 가격 변화
	ChangeRate           float64 `json:"change_rate"`             // 전일 종가 대비 가격 변화율
	ConvertedTradePrice  float64 `json:"converted_trade_price"`   // 종가 환산 가격 (옵션)
}

// ListCandlesDaysRequest 일 캔들 조회 요청 파라미터
type ListCandlesDaysRequest struct {
	Market              string `json:"market"`                // 조회할 페어(거래쌍, 필수)
	To                  string `json:"to"`                    // 조회 기간의 종료 시각 (선택)
	Count               int    `json:"count"`                 // 조회할 캔들 개수 (최대 200, 선택)
	ConvertingPriceUnit string `json:"converting_price_unit"` // 종가 환산 통화 (선택)
}

// ListCandlesDays 일 캔들 조회 (GET /v1/candles/days)
func (c *Client) ListCandlesDays(ctx context.Context, req *ListCandlesDaysRequest) ([]CandleDay, error) {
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
	if req.ConvertingPriceUnit != "" {
		query["converting_price_unit"] = req.ConvertingPriceUnit
	}

	var candles []CandleDay
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/days", query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// CandleWeek 주 캔들
type CandleWeek struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
	FirstDayOfPeriod     string  `json:"first_day_of_period"`     // 캔들 집계 시작일자
}

// ListCandlesWeeksRequest 주 캔들 조회 요청 파라미터
type ListCandlesWeeksRequest struct {
	Market string `json:"market"` // 조회할 페어(거래쌍, 필수)
	To     string `json:"to"`     // 조회 기간의 종료 시각 (선택)
	Count  int    `json:"count"`  // 조회할 캔들 개수 (최대 200, 선택)
}

// ListCandlesWeeks 주 캔들 조회 (GET /v1/candles/weeks)
func (c *Client) ListCandlesWeeks(ctx context.Context, req *ListCandlesWeeksRequest) ([]CandleWeek, error) {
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

	var candles []CandleWeek
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/weeks", query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// CandleMonth 월 캔들
type CandleMonth struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
	FirstDayOfPeriod     string  `json:"first_day_of_period"`     // 캔들 집계 시작일자
}

// ListCandlesMonthsRequest 월 캔들 조회 요청 파라미터
type ListCandlesMonthsRequest struct {
	Market string `json:"market"` // 조회할 페어(거래쌍, 필수)
	To     string `json:"to"`     // 조회 기간의 종료 시각 (선택)
	Count  int    `json:"count"`  // 조회할 캔들 개수 (최대 200, 선택)
}

// ListCandlesMonths 월 캔들 조회 (GET /v1/candles/months)
func (c *Client) ListCandlesMonths(ctx context.Context, req *ListCandlesMonthsRequest) ([]CandleMonth, error) {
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

	var candles []CandleMonth
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/months", query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// CandleYear 연 캔들
type CandleYear struct {
	Market               string  `json:"market"`                  // 페어(거래쌍)의 코드
	CandleDateTimeUtc    string  `json:"candle_date_time_utc"`    // 캔들 구간의 시작 시각 (UTC 기준)
	CandleDateTimeKst    string  `json:"candle_date_time_kst"`    // 캔들 구간의 시작 시각 (KST 기준)
	OpeningPrice         float64 `json:"opening_price"`           // 시가
	HighPrice            float64 `json:"high_price"`              // 고가
	LowPrice             float64 `json:"low_price"`               // 저가
	TradePrice           float64 `json:"trade_price"`             // 종가
	Timestamp            int64   `json:"timestamp"`               // 캔들의 마지막 틱이 저장된 시각의 타임스탬프 (ms)
	CandleAccTradePrice  float64 `json:"candle_acc_trade_price"`  // 캔들 동안의 누적 거래 금액
	CandleAccTradeVolume float64 `json:"candle_acc_trade_volume"` // 캔들 동안의 누적 거래된 디지털 자산의 수량
	FirstDayOfPeriod     string  `json:"first_day_of_period"`     // 캔들 집계 시작일자
}

// ListCandlesYearsRequest 연 캔들 조회 요청 파라미터
type ListCandlesYearsRequest struct {
	Market string `json:"market"` // 조회할 페어(거래쌍, 필수)
	To     string `json:"to"`     // 조회 기간의 종료 시각 (선택)
	Count  int    `json:"count"`  // 조회할 캔들 개수 (최대 200, 선택)
}

// ListCandlesYears 연 캔들 조회 (GET /v1/candles/years)
func (c *Client) ListCandlesYears(ctx context.Context, req *ListCandlesYearsRequest) ([]CandleYear, error) {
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

	var candles []CandleYear
	if err := c.DoQuery(ctx, http.MethodGet, false, "/v1/candles/years", query, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}
