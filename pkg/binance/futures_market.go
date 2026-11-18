package binance

import (
	"context"
	"net/http"
)

// 계약 종류 상수 (GET /fapi/v1/exchangeInfo symbols[].contractType)
const (
	ContractTypePerpetual       = "PERPETUAL"         // 무기한 선물
	ContractTypeTradFiPerpetual = "TRADIFI_PERPETUAL" // TradFi 기초자산 무기한 선물
	ContractTypeCurrentQuarter  = "CURRENT_QUARTER"   // 이번 분기물
	ContractTypeNextQuarter     = "NEXT_QUARTER"      // 다음 분기물
)

// 선물 심볼 거래 상태 상수 (symbols[].status)
const (
	FuturesStatusTrading        = "TRADING"         // 거래 중
	FuturesStatusSettling       = "SETTLING"        // 정산 중
	FuturesStatusPendingTrading = "PENDING_TRADING" // 상장 대기
)

// FuturesFilter 는 선물 심볼 거래 규칙 필터입니다.
// filterType 에 따라 아래 필드 중 일부만 채워집니다. 선물은 스팟의 NOTIONAL 대신
// MIN_NOTIONAL(notional)을 쓰고, 호가 상·하한은 PERCENT_PRICE 배수로 제한합니다.
type FuturesFilter struct {
	FilterType        string `json:"filterType"`        // 필터 종류
	MinPrice          string `json:"minPrice"`          // 최소 주문 단가 (PRICE_FILTER)
	MaxPrice          string `json:"maxPrice"`          // 최대 주문 단가 (PRICE_FILTER)
	TickSize          string `json:"tickSize"`          // 호가 단위 (PRICE_FILTER)
	MinQty            string `json:"minQty"`            // 최소 주문 수량 (LOT_SIZE, MARKET_LOT_SIZE)
	MaxQty            string `json:"maxQty"`            // 최대 주문 수량 (LOT_SIZE, MARKET_LOT_SIZE)
	StepSize          string `json:"stepSize"`          // 수량 단위 (LOT_SIZE, MARKET_LOT_SIZE)
	Limit             int    `json:"limit"`             // 최대 주문 수 (MAX_NUM_ORDERS)
	Notional          string `json:"notional"`          // 최소 주문 금액 (MIN_NOTIONAL)
	MultiplierUp      string `json:"multiplierUp"`      // 기준가 대비 최대 배수 (PERCENT_PRICE)
	MultiplierDown    string `json:"multiplierDown"`    // 기준가 대비 최소 배수 (PERCENT_PRICE)
	MultiplierDecimal string `json:"multiplierDecimal"` // 배수 소수점 자릿수 (PERCENT_PRICE)
}

// FuturesSymbolInfo 는 USDⓈ-M 선물 심볼 정보입니다. (GET /fapi/v1/exchangeInfo)
// 스팟 SymbolInfo 와 달리 pair/contractType/marginAsset/deliveryDate 가 있고,
// 스팟 전용 필드(iceberg/OCO/permissions)는 없습니다.
type FuturesSymbolInfo struct {
	Symbol             string          `json:"symbol"`             // 심볼 (예: BTCUSDT)
	Pair               string          `json:"pair"`               // 페어 (예: BTCUSDT)
	ContractType       string          `json:"contractType"`       // 계약 종류
	DeliveryDate       int64           `json:"deliveryDate"`       // 인도 시각 (ms, 무기한은 4133404800000)
	OnboardDate        int64           `json:"onboardDate"`        // 상장 시각 (ms)
	Status             string          `json:"status"`             // 거래 상태
	BaseAsset          string          `json:"baseAsset"`          // 기준 자산 (예: BTC)
	QuoteAsset         string          `json:"quoteAsset"`         // 호가 자산 (예: USDT)
	MarginAsset        string          `json:"marginAsset"`        // 증거금 자산
	PricePrecision     int             `json:"pricePrecision"`     // 가격 소수점 자릿수 (tickSize 대신 쓰지 말 것)
	QuantityPrecision  int             `json:"quantityPrecision"`  // 수량 소수점 자릿수 (stepSize 대신 쓰지 말 것)
	BaseAssetPrecision int             `json:"baseAssetPrecision"` // 기준 자산 소수점 자릿수
	QuotePrecision     int             `json:"quotePrecision"`     // 호가 자산 소수점 자릿수
	UnderlyingType     string          `json:"underlyingType"`     // 기초자산 유형 (예: COIN)
	UnderlyingSubType  []string        `json:"underlyingSubType"`  // 기초자산 분류 (예: PoW, Crypto)
	TriggerProtect     string          `json:"triggerProtect"`     // priceProtect 주문 허용 임계값
	LiquidationFee     string          `json:"liquidationFee"`     // 청산 수수료율
	MarketTakeBound    string          `json:"marketTakeBound"`    // 마크가 대비 시장가 허용 괴리율
	OrderTypes         []string        `json:"orderTypes"`         // 지원 주문 유형
	TimeInForce        []string        `json:"timeInForce"`        // 지원 주문 유효 조건
	Filters            []FuturesFilter `json:"filters"`            // 거래 규칙 필터
}

// FuturesAsset 은 선물 계정에서 증거금으로 쓸 수 있는 자산 정보입니다.
type FuturesAsset struct {
	Asset             string `json:"asset"`             // 자산 (예: USDT)
	MarginAvailable   bool   `json:"marginAvailable"`   // 다자산 모드에서 증거금 사용 가능 여부
	AutoAssetExchange string `json:"autoAssetExchange"` // 다자산 모드 자동 교환 임계값
}

// FuturesExchangeInfo 는 USDⓈ-M 선물 exchangeInfo 전체 응답입니다.
type FuturesExchangeInfo struct {
	Timezone        string              `json:"timezone"`        // 서버 타임존
	ServerTime      int64               `json:"serverTime"`      // 서버 시각 (ms)
	FuturesType     string              `json:"futuresType"`     // 선물 유형 (U_MARGINED)
	RateLimits      []RateLimit         `json:"rateLimits"`      // 요청 제한 정보 (스팟과 같은 구조)
	ExchangeFilters []FuturesFilter     `json:"exchangeFilters"` // 거래소 단위 필터
	Assets          []FuturesAsset      `json:"assets"`          // 증거금 자산 목록
	Symbols         []FuturesSymbolInfo `json:"symbols"`         // 심볼 목록
}

// GetExchangeInfo 는 선물 거래 규칙·심볼 전체 응답을 조회합니다. (GET /fapi/v1/exchangeInfo)
// fapi 는 symbol/symbols/contractType 같은 필터 파라미터를 무시하고 항상 전체를 반환하므로
// 파라미터 없이 호출합니다. 요청 가중치: 1.
func (c *FuturesClient) GetExchangeInfo(ctx context.Context) (*FuturesExchangeInfo, error) {
	var info FuturesExchangeInfo
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/exchangeInfo", nil, &info); err != nil {
		return nil, err
	}

	return &info, nil
}

// ListPerpetuals 는 무기한 선물(PERPETUAL, TRADIFI_PERPETUAL) 심볼만 추려 반환합니다.
// 분기물(CURRENT_QUARTER, NEXT_QUARTER)은 만기가 있어 조회 대상에서 제외합니다.
func (c *FuturesClient) ListPerpetuals(ctx context.Context) ([]FuturesSymbolInfo, error) {
	info, err := c.GetExchangeInfo(ctx)
	if err != nil {
		return nil, err
	}

	perpetuals := make([]FuturesSymbolInfo, 0, len(info.Symbols))
	for _, s := range info.Symbols {
		if s.IsPerpetual() {
			perpetuals = append(perpetuals, s)
		}
	}

	return perpetuals, nil
}

// IsPerpetual 은 무기한 계약(PERPETUAL, TRADIFI_PERPETUAL)인지 확인합니다.
func (s FuturesSymbolInfo) IsPerpetual() bool {
	switch s.ContractType {
	case ContractTypePerpetual, ContractTypeTradFiPerpetual:
		return true
	}

	return false
}
