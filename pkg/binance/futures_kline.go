package binance

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// FuturesKline 은 USDⓈ-M 선물 캔들입니다. (GET /fapi/v1/klines)
//
// 배열 응답이라 필드 순서로 매핑합니다. Binance 규격:
//
//	[0] openTime, [1] open, [2] high, [3] low, [4] close, [5] volume,
//	[6] closeTime, [7] quoteAssetVolume, [8] trades,
//	[9] takerBuyBase, [10] takerBuyQuote, [11] ignore
type FuturesKline struct {
	Symbol           string  `json:"-"`
	Interval         string  `json:"-"`
	OpenTime         int64   `json:"-"`
	Open             float64 `json:"-"`
	High             float64 `json:"-"`
	Low              float64 `json:"-"`
	Close            float64 `json:"-"`
	Volume           float64 `json:"-"`
	CloseTime        int64   `json:"-"`
	QuoteAssetVolume float64 `json:"-"`
	Trades           int64   `json:"-"`
}

// ListFuturesKlinesRequest 는 선물 캔들 조회 파라미터입니다.
type ListFuturesKlinesRequest struct {
	Symbol    string `json:"symbol"`
	Interval  string `json:"interval"`
	StartTime int64  `json:"startTime"`
	EndTime   int64  `json:"endTime"`
	// Limit 은 최대 1500 입니다. 1000 을 넘으면 weight 가 10 으로 올라갑니다.
	Limit int `json:"limit"`
}

// ListFuturesKlines 는 선물 캔들을 조회합니다. (GET /fapi/v1/klines)
//
// 서명이 필요 없는 공개 엔드포인트입니다.
// 요청 가중치: limit <= 100 이면 1, <= 500 이면 2, <= 1000 이면 5, 그 이상 10.
func (c *FuturesClient) ListFuturesKlines(ctx context.Context, req *ListFuturesKlinesRequest) ([]FuturesKline, error) {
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

	var raw [][]any
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/klines", query, &raw); err != nil {
		return nil, err
	}

	out := make([]FuturesKline, 0, len(raw))
	for _, row := range raw {
		if len(row) < 11 {
			return nil, fmt.Errorf("선물 캔들 응답 형식이 예상과 다릅니다 (필드 %d개)", len(row))
		}
		k, err := parseFuturesKline(row)
		if err != nil {
			return nil, err
		}
		k.Symbol = req.Symbol
		k.Interval = req.Interval
		out = append(out, k)
	}
	return out, nil
}

// parseFuturesKline 은 배열 행을 구조체로 옮깁니다.
// 숫자는 문자열로 오므로 파싱하고, 실패하면 오류를 돌려줍니다 —
// 0 으로 두면 김프 계산이 조용히 틀어집니다.
func parseFuturesKline(row []any) (FuturesKline, error) {
	var k FuturesKline
	var err error

	if k.OpenTime, err = rowInt64(row[0]); err != nil {
		return k, fmt.Errorf("openTime: %w", err)
	}
	if k.Open, err = rowFloat(row[1]); err != nil {
		return k, fmt.Errorf("open: %w", err)
	}
	if k.High, err = rowFloat(row[2]); err != nil {
		return k, fmt.Errorf("high: %w", err)
	}
	if k.Low, err = rowFloat(row[3]); err != nil {
		return k, fmt.Errorf("low: %w", err)
	}
	if k.Close, err = rowFloat(row[4]); err != nil {
		return k, fmt.Errorf("close: %w", err)
	}
	if k.Volume, err = rowFloat(row[5]); err != nil {
		return k, fmt.Errorf("volume: %w", err)
	}
	if k.CloseTime, err = rowInt64(row[6]); err != nil {
		return k, fmt.Errorf("closeTime: %w", err)
	}
	if k.QuoteAssetVolume, err = rowFloat(row[7]); err != nil {
		return k, fmt.Errorf("quoteAssetVolume: %w", err)
	}
	if k.Trades, err = rowInt64(row[8]); err != nil {
		return k, fmt.Errorf("trades: %w", err)
	}
	return k, nil
}

func rowFloat(v any) (float64, error) {
	s, ok := v.(string)
	if !ok {
		return 0, fmt.Errorf("문자열이 아닙니다: %T", v)
	}
	return strconv.ParseFloat(s, 64)
}

func rowInt64(v any) (int64, error) {
	switch x := v.(type) {
	case string:
		return strconv.ParseInt(x, 10, 64)
	case float64:
		return int64(x), nil
	default:
		return 0, fmt.Errorf("숫자가 아닙니다: %T", v)
	}
}
