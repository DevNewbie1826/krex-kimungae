package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// 캔들 간격 상수 (GET /api/v3/klines interval 파라미터, 대소문자 구분)
const (
	Interval1s  = "1s"  // 1초
	Interval1m  = "1m"  // 1분
	Interval3m  = "3m"  // 3분
	Interval5m  = "5m"  // 5분
	Interval15m = "15m" // 15분
	Interval30m = "30m" // 30분
	Interval1h  = "1h"  // 1시간
	Interval2h  = "2h"  // 2시간
	Interval4h  = "4h"  // 4시간
	Interval6h  = "6h"  // 6시간
	Interval8h  = "8h"  // 8시간
	Interval12h = "12h" // 12시간
	Interval1d  = "1d"  // 1일
	Interval3d  = "3d"  // 3일
	Interval1w  = "1w"  // 1주
	Interval1M  = "1M"  // 1개월 ('M' 은 월, 'm' 은 분)
)

// Kline 은 캔들 한 개입니다.
// Upbit 의 Candle* 구조체들(초/분/일/주/월/연)에 대응하며, Binance 는 interval 문자열 하나로 통일합니다.
// 가격 필드는 정밀도 보존을 위해 문자열입니다.
type Kline struct {
	Symbol              string `json:"symbol"`              // 요청 심볼
	Interval            string `json:"interval"`            // 캔들 간격
	OpenTime            int64  `json:"openTime"`            // 캔들 시작 시각 (ms)
	Open                string `json:"open"`                // 시가
	High                string `json:"high"`                // 고가
	Low                 string `json:"low"`                 // 저가
	Close               string `json:"close"`               // 종가
	Volume              string `json:"volume"`              // 기준 자산 거래량
	CloseTime           int64  `json:"closeTime"`           // 캔들 종료 시각 (ms)
	QuoteAssetVolume    string `json:"quoteAssetVolume"`    // 호가 자산 거래량
	TradeCount          int64  `json:"tradeCount"`          // 체결 건수
	TakerBuyBaseVolume  string `json:"takerBuyBaseVolume"`  // 테이커 매수 기준 자산 거래량
	TakerBuyQuoteVolume string `json:"takerBuyQuoteVolume"` // 테이커 매수 호가 자산 거래량
}

// UnmarshalJSON 은 Binance 배열 응답을 Kline 으로 디코딩합니다.
// 형식: [openTime, open, high, low, close, volume, closeTime, quoteVol, trades, takerBase, takerQuote, ignore]
func (k *Kline) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) < 11 {
		return fmt.Errorf("kline 응답은 최소 11개 원소가 필요합니다 (받은 개수: %d)", len(raw))
	}

	fields := []struct {
		index int
		dest  any
	}{
		{0, &k.OpenTime},
		{1, &k.Open},
		{2, &k.High},
		{3, &k.Low},
		{4, &k.Close},
		{5, &k.Volume},
		{6, &k.CloseTime},
		{7, &k.QuoteAssetVolume},
		{8, &k.TradeCount},
		{9, &k.TakerBuyBaseVolume},
		{10, &k.TakerBuyQuoteVolume},
	}

	for _, f := range fields {
		if err := json.Unmarshal(raw[f.index], f.dest); err != nil {
			return err
		}
	}

	return nil
}

// ListCandlesRequest 는 캔들 조회 파라미터입니다.
type ListCandlesRequest struct {
	Symbol    string `json:"symbol"`    // 심볼 (필수)
	Interval  string `json:"interval"`  // 캔들 간격 (필수, Interval* 상수)
	StartTime int64  `json:"startTime"` // 조회 시작 시각 (ms, 선택)
	EndTime   int64  `json:"endTime"`   // 조회 종료 시각 (ms, 선택)
	Limit     int    `json:"limit"`     // 개수 (기본 500, 최대 1000)
}

// ListCandles 는 캔들(Kline) 데이터를 조회합니다. (GET /api/v3/klines)
// Upbit 의 ListCandlesSeconds/Minutes/Days/Weeks/Months/Years 를 interval 하나로 통합한 형태입니다.
// 요청 가중치: 2.
func (c *Client) ListCandles(ctx context.Context, req *ListCandlesRequest) ([]Kline, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}
	if req.Interval == "" {
		return nil, errMissing("interval")
	}

	query := map[string]any{
		"symbol":   req.Symbol,
		"interval": req.Interval,
	}
	if req.StartTime > 0 {
		query["startTime"] = req.StartTime
	}
	if req.EndTime > 0 {
		query["endTime"] = req.EndTime
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}

	var klines []Kline
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/klines", query, &klines); err != nil {
		return nil, err
	}

	for i := range klines {
		klines[i].Symbol = req.Symbol
		klines[i].Interval = req.Interval
	}

	return klines, nil
}
