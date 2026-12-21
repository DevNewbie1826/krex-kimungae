package binance

import (
	"context"
	"net/http"
)

// FuturesBookTicker 는 USDⓈ-M 선물 최우선 호가입니다. (GET /fapi/v1/ticker/bookTicker)
//
// 대시보드는 WS bookTicker 를 쓰지만, 주문 직전 값은 REST 로 다시 읽습니다.
// WS 는 수신 지연이 있고, 주문 가격의 근거는 "지금 이 순간"의 호가여야 하기 때문입니다.
type FuturesBookTicker struct {
	Symbol   string `json:"symbol"`
	BidPrice string `json:"bidPrice"`
	BidQty   string `json:"bidQty"`
	AskPrice string `json:"askPrice"`
	AskQty   string `json:"askQty"`
	Time     int64  `json:"time"`
}

// GetBookTicker 는 심볼의 최우선 호가를 조회합니다. (공개 엔드포인트, 요청 가중치 2)
func (c *FuturesClient) GetBookTicker(ctx context.Context, symbol string) (*FuturesBookTicker, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}

	var result FuturesBookTicker
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/ticker/bookTicker",
		map[string]any{"symbol": symbol}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
