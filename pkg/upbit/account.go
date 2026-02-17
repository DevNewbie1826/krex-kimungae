package upbit

import (
	"context"
	"net/http"
)

// UnitCurrency 계정 잔고 단위
type UnitCurrency struct {
	Currency            string `json:"currency"`               // 통화 코드
	Balance             string `json:"balance"`                // 주문 가능 수량 또는 금액
	Locked              string `json:"locked"`                 // 출금이나 주문 등에 잠겨 있는 잔액
	AvgBuyPrice         string `json:"avg_buy_price"`          // 매수 평균가
	AvgBuyPriceModified bool   `json:"avg_buy_price_modified"` // 매수 평균가 수정 여부
	UnitCurrency        string `json:"unit_currency"`          // 평단가 기준 통화
}

// GetAccounts 계정 잔고 조회 (GET /v1/accounts)
func (c *Client) GetAccounts(ctx context.Context) ([]UnitCurrency, error) {
	var balances []UnitCurrency
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/accounts", nil, &balances)
	return balances, err
}
