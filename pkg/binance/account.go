package binance

import (
	"context"
	"net/http"
)

// Account 는 자산별 잔고입니다. (Binance: asset/free/locked)
type Account struct {
	Asset  string `json:"asset"`  // 자산 코드 (예: BTC, USDT)
	Free   string `json:"free"`   // 주문 가능 수량
	Locked string `json:"locked"` // 주문 등으로 잠긴 수량
}

// CommissionRates 는 수수료율 집합입니다.
type CommissionRates struct {
	Maker  string `json:"maker"`  // 메이커 수수료율
	Taker  string `json:"taker"`  // 테이커 수수료율
	Buyer  string `json:"buyer"`  // 매수 수수료율
	Seller string `json:"seller"` // 매도 수수료율
}

// AccountInfo 는 계정 전체 정보입니다. (GET /api/v3/account)
type AccountInfo struct {
	MakerCommission  int             `json:"makerCommission"`  // 메이커 수수료 (1e-4 단위)
	TakerCommission  int             `json:"takerCommission"`  // 테이커 수수료 (1e-4 단위)
	BuyerCommission  int             `json:"buyerCommission"`  // 매수 수수료 (1e-4 단위)
	SellerCommission int             `json:"sellerCommission"` // 매도 수수료 (1e-4 단위)
	CommissionRates  CommissionRates `json:"commissionRates"`  // 수수료율
	CanTrade         bool            `json:"canTrade"`         // 거래 가능 여부
	CanWithdraw      bool            `json:"canWithdraw"`      // 출금 가능 여부
	CanDeposit       bool            `json:"canDeposit"`       // 입금 가능 여부
	UpdateTime       int64           `json:"updateTime"`       // 갱신 시각 (ms)
	AccountType      string          `json:"accountType"`      // 계정 유형 (SPOT 등)
	Balances         []Account       `json:"balances"`         // 자산별 잔고
	Permissions      []string        `json:"permissions"`      // 계정 권한 목록
	UID              int64           `json:"uid"`              // 계정 UID
}

// GetAccountInfoRequest 는 계정 정보 조회 파라미터입니다.
type GetAccountInfoRequest struct {
	OmitZeroBalances bool `json:"omitZeroBalances"` // 잔고가 0인 자산 제외 여부
}

// GetAccountInfo 는 계정 전체 정보를 조회합니다. (GET /api/v3/account)
// 요청 가중치: 20.
func (c *Client) GetAccountInfo(ctx context.Context, req *GetAccountInfoRequest) (*AccountInfo, error) {
	query := map[string]any{}
	if req != nil && req.OmitZeroBalances {
		query["omitZeroBalances"] = true
	}

	var info AccountInfo
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/account", query, &info); err != nil {
		return nil, err
	}

	return &info, nil
}

// GetAccounts 는 자산별 잔고 목록을 조회합니다. (GET /api/v3/account)
func (c *Client) GetAccounts(ctx context.Context) ([]Account, error) {
	info, err := c.GetAccountInfo(ctx, nil)
	if err != nil {
		return nil, err
	}

	return info.Balances, nil
}

// Commission 은 심볼별 수수료율 정보입니다. (GET /api/v3/account/commission)
type Commission struct {
	Symbol             string             `json:"symbol"`             // 심볼
	StandardCommission CommissionRates    `json:"standardCommission"` // 표준 수수료율
	SpecialCommission  CommissionRates    `json:"specialCommission"`  // 특별 수수료율
	TaxCommission      CommissionRates    `json:"taxCommission"`      // 세금 수수료율
	Discount           CommissionDiscount `json:"discount"`           // BNB 할인 정보
}

// CommissionDiscount 는 수수료 할인 정보입니다.
type CommissionDiscount struct {
	EnabledForAccount bool   `json:"enabledForAccount"` // 계정 단위 할인 활성 여부
	EnabledForSymbol  bool   `json:"enabledForSymbol"`  // 심볼 단위 할인 활성 여부
	DiscountAsset     string `json:"discountAsset"`     // 할인 자산 (예: BNB)
	Discount          string `json:"discount"`          // 할인 배율 (0.75 = 표준 수수료의 75%)
}

// GetCommission 은 심볼별 현재 계정의 수수료율을 조회합니다. (GET /api/v3/account/commission)
// 요청 가중치: 20.
func (c *Client) GetCommission(ctx context.Context, symbol string) (*Commission, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}

	var commission Commission
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/account/commission", map[string]any{
		"symbol": symbol,
	}, &commission); err != nil {
		return nil, err
	}

	return &commission, nil
}
