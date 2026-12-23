package binance

import (
	"context"
	"math"
	"net/http"
	"strconv"
)

// FundingInfo 는 한 심볼의 다음 펀딩 정산 정보입니다.
//
// ## 필드명 주의: LastFundingRate 는 "과거"가 아니라 "다음" 예상치입니다
//
// 바이낸스 응답 필드 이름은 lastFundingRate 지만, 값은 **아직 정산되지 않은
// 다음 정산에 적용될 예상치**입니다. 실측으로 확인했습니다:
//
//	마지막 정산(16:00) = 0.00002551
//	lastFundingRate    = -0.00001194   ← 다름. 다음(00:00) 예상치
//
// 필드명이 오해를 부르므로 이 구조체에서는 이름을 그대로 두되(응답 매핑
// 편의) 의미를 여기 고정합니다. 시장이 움직이면 정산 직전까지 바뀌므로
// 탈출 판단은 **정산 직전에 다시 읽어야** 합니다.
//
// ## 숏 포지션 기준 해석
//
//   - rate > 0 → 롱이 숏에게 지급 → **숏이 받음**
//   - rate < 0 → 숏이 롱에게 지급 → **숏이 냄**
type FundingInfo struct {
	Symbol          string  `json:"symbol"`
	MarkPrice       float64 `json:"markPrice"`
	LastFundingRate float64 `json:"lastFundingRate"`
	NextFundingTime int64   `json:"nextFundingTime"`
	NowMS           int64   `json:"nowMs"`
}

// MinutesToFunding 은 다음 정산까지 남은 분입니다.
func (f FundingInfo) MinutesToFunding() float64 {
	return float64(f.NextFundingTime-f.NowMS) / 60000.0
}

// ShortPaysKRW 는 다음 정산에서 숏이 지급할 금액(원)입니다.
// 양수 펀딩이면 숏이 받으므로 음수를 돌려줍니다(지급이 아님).
//
// qty 의 부호는 무시하고 절대값으로 계산합니다. 바이낸스 positionRisk 의
// positionAmt 처럼 숏 포지션에서 음수로 오는 값을 부호 그대로 넘겨도 됩니다.
//
// 명목은 **markPrice** 기준입니다. 바이낸스는 펀딩을 mark 가격 명목으로
// 계산하므로 지수/최종가가 아니라 mark 를 씁니다.
func (f FundingInfo) ShortPaysKRW(qty float64, usdkrw float64) float64 {
	// funding = rate × 명목(USDT). 명목 = |qty| × markPrice
	notionalUSDT := math.Abs(qty) * f.MarkPrice
	// 숏은 rate 만큼 받으므로 지급액은 부호를 뒤집습니다.
	return -f.LastFundingRate * notionalUSDT * usdkrw
}

// premiumIndexDTO 는 응답 원본입니다. 문자열로 오는 필드를 직접 파싱합니다.
type premiumIndexDTO struct {
	Symbol          string `json:"symbol"`
	MarkPrice       string `json:"markPrice"`
	LastFundingRate string `json:"lastFundingRate"`
	NextFundingTime int64  `json:"nextFundingTime"`
	Time            int64  `json:"time"`
}

// GetFunding 은 심볼의 현재 펀딩 정보를 조회합니다. (GET /fapi/v1/premiumIndex, 공개)
func (c *FuturesClient) GetFunding(ctx context.Context, symbol string) (*FundingInfo, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}

	var dto premiumIndexDTO
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/premiumIndex",
		map[string]any{"symbol": symbol}, &dto); err != nil {
		return nil, err
	}

	return &FundingInfo{
		Symbol:          dto.Symbol,
		MarkPrice:       parseDecimal(dto.MarkPrice),
		LastFundingRate: parseDecimal(dto.LastFundingRate),
		NextFundingTime: dto.NextFundingTime,
		NowMS:           dto.Time,
	}, nil
}

// parseDecimal 은 선물 응답의 문자열 숫자를 float64 로 바꿉니다.
// 빈 값이나 해석 불가는 0 으로 둡니다(호출자가 0 을 "정보 없음"으로 판단).
func parseDecimal(s string) float64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

// FundingRateRecord 는 과거 펀딩 정산 1건입니다. (GET /fapi/v1/fundingRate)
type FundingRateRecord struct {
	Symbol      string
	FundingRate float64
	TimeMs      int64 // 정산 시각
}

// fundingRateDTO 는 /fapi/v1/fundingRate 응답 원본입니다.
// fundingRate 는 문자열, fundingTime 은 밀리초 정수로 옵니다.
type fundingRateDTO struct {
	Symbol      string `json:"symbol"`
	FundingRate string `json:"fundingRate"`
	FundingTime int64  `json:"fundingTime"`
}

// ListFundingRates 는 기간 내 펀딩 정산 이력을 조회합니다. (공개 엔드포인트)
//
// startMs~endMs 는 정산 시각 기준입니다. 바이낸스는 한 번에 최대 1000건을
// 돌려주므로, 8시간 주기 기준 약 333일까지 한 번에 받습니다. 그보다 긴
// 구간은 호출자가 나눠 부르되, 같은 정산이 중복되지 않게 endMs 를 앞
// 정산 시각으로 옮겨 재호출해야 합니다.
//
// 응답은 정산 시각 오름차순입니다. limit 은 1~1000 입니다.
func (c *FuturesClient) ListFundingRates(ctx context.Context, symbol string, startMs, endMs int64, limit int) ([]FundingRateRecord, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	q := map[string]any{"symbol": symbol, "limit": limit}
	if startMs > 0 {
		q["startTime"] = startMs
	}
	if endMs > 0 {
		q["endTime"] = endMs
	}

	var dto []fundingRateDTO
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/fundingRate", q, &dto); err != nil {
		return nil, err
	}

	out := make([]FundingRateRecord, 0, len(dto))
	for _, d := range dto {
		out = append(out, FundingRateRecord{
			Symbol:      d.Symbol,
			FundingRate: parseDecimal(d.FundingRate),
			TimeMs:      d.FundingTime,
		})
	}
	return out, nil
}
