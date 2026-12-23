package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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
	if k.decodeKlineRow(data) {
		return nil
	}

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

// decodeKlineRow 는 Binance 캔들 행을 한 번 훑어 디코딩합니다.
// 흔한 형태(이스케이프·비ASCII 문자열 없음, 11~12원소, 정수·문자열·null)만 처리하고,
// 그 밖의 입력은 false 를 돌려주어 기존 encoding/json 경로가 오류와 부분 갱신을 그대로 재현하게 합니다.
func (k *Kline) decodeKlineRow(data []byte) bool {
	if k == nil {
		return false
	}
	trimmed := trimJSON(data)
	if len(trimmed) < 2 || trimmed[0] != '[' {
		return false
	}

	tmp := *k
	var spans [11][2]int // -1 이면 null 이라 기존 값을 유지합니다.
	for i := range spans {
		spans[i][0] = -1
	}

	i := 1
	for field := 0; field < 11; field++ {
		i = skipJSONSpace(trimmed, i)
		if field > 0 {
			if i >= len(trimmed) || trimmed[i] != ',' {
				return false
			}
			i = skipJSONSpace(trimmed, i+1)
		}
		if hasJSONNull(trimmed, i) {
			i += 4
			continue
		}
		if field == 0 || field == 6 || field == 8 {
			v, next, ok := parseKlineInt(trimmed, i)
			if !ok {
				return false
			}
			switch field {
			case 0:
				tmp.OpenTime = v
			case 6:
				tmp.CloseTime = v
			case 8:
				tmp.TradeCount = v
			}
			i = next
			continue
		}
		start, end, next, ok := parseKlineString(trimmed, i)
		if !ok {
			return false
		}
		spans[field] = [2]int{start, end}
		i = next
	}

	i = skipJSONSpace(trimmed, i)
	if i < len(trimmed) && trimmed[i] == ',' {
		var ok bool
		i, ok = skipKlineIgnored(trimmed, skipJSONSpace(trimmed, i+1))
		if !ok {
			return false
		}
		i = skipJSONSpace(trimmed, i)
	}
	if i >= len(trimmed) || trimmed[i] != ']' || skipJSONSpace(trimmed, i+1) != len(trimmed) {
		return false
	}

	row := string(trimmed)
	dest := [11]*string{
		nil, &tmp.Open, &tmp.High, &tmp.Low, &tmp.Close, &tmp.Volume,
		nil, &tmp.QuoteAssetVolume, nil, &tmp.TakerBuyBaseVolume, &tmp.TakerBuyQuoteVolume,
	}
	for field, sp := range spans {
		if sp[0] >= 0 {
			*dest[field] = row[sp[0]:sp[1]]
		}
	}
	*k = tmp
	return true
}

func skipJSONSpace(data []byte, i int) int {
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func isKlineDelimiter(c byte) bool {
	return c == ',' || c == ']' || c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func hasJSONNull(data []byte, i int) bool {
	if i+4 > len(data) || data[i] != 'n' || data[i+1] != 'u' || data[i+2] != 'l' || data[i+3] != 'l' {
		return false
	}
	return i+4 == len(data) || isKlineDelimiter(data[i+4])
}

// parseKlineInt 는 소수·지수 없는 정수 리터럴만 받습니다. 나머지는 encoding/json 경로가 오류를 냅니다.
func parseKlineInt(data []byte, i int) (int64, int, bool) {
	start := i
	if i < len(data) && data[i] == '-' {
		i++
	}
	if i >= len(data) || data[i] < '0' || data[i] > '9' {
		return 0, i, false
	}
	if data[i] == '0' {
		i++
		if i < len(data) && data[i] >= '0' && data[i] <= '9' {
			return 0, i, false
		}
	} else {
		for i < len(data) && data[i] >= '0' && data[i] <= '9' {
			i++
		}
	}
	if i < len(data) && !isKlineDelimiter(data[i]) {
		return 0, i, false
	}
	v, err := strconv.ParseInt(string(data[start:i]), 10, 64)
	if err != nil {
		return 0, i, false
	}
	return v, i, true
}

// parseKlineString 은 이스케이프·제어문자·비ASCII 가 없는 문자열만 받습니다.
func parseKlineString(data []byte, i int) (start, end, next int, ok bool) {
	if i >= len(data) || data[i] != '"' {
		return 0, 0, i, false
	}
	start = i + 1
	for j := start; j < len(data); j++ {
		c := data[j]
		if c == '"' {
			return start, j, j + 1, true
		}
		if c < 0x20 || c == '\\' || c >= 0x80 {
			return 0, 0, j, false
		}
	}
	return 0, 0, len(data), false
}

// skipKlineIgnored 는 12번째(무시하는) 원소 중 흔한 형태만 건너뜁니다.
func skipKlineIgnored(data []byte, i int) (int, bool) {
	if hasJSONNull(data, i) {
		return i + 4, true
	}
	if i < len(data) && data[i] == '"' {
		_, _, next, ok := parseKlineString(data, i)
		return next, ok
	}
	if i < len(data) && (data[i] == '-' || (data[i] >= '0' && data[i] <= '9')) {
		_, next, ok := parseKlineInt(data, i)
		return next, ok
	}
	return i, false
}
