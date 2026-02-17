package bithumb

import (
	"context"
	"net/http"
)

// Account 개별 계좌 정보
type Account struct {
	Currency            string `json:"currency"`               // 화폐 코드 (예: KRW, BTC, ETH)
	Balance             string `json:"balance"`                // 주문가능 금액/수량
	Locked              string `json:"locked"`                 // 주문 중 묶여있는 금액/수량
	AvgBuyPrice         string `json:"avg_buy_price"`          // 매수평균가
	AvgBuyPriceModified bool   `json:"avg_buy_price_modified"` // 매수평균가 수정 여부
	UnitCurrency        string `json:"unit_currency"`          // 평단가 기준 화폐
}

// AccountsResponse 전체 계좌 조회 응답
type AccountsResponse []Account

// GetAccounts 전체 계좌 조회 (GET /v1/accounts)
func (c *Client) GetAccounts(ctx context.Context) (AccountsResponse, error) {
	var accounts AccountsResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/accounts", nil, &accounts)
	return accounts, err
}
