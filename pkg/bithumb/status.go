package bithumb

import (
	"context"
	"net/http"
)

// WalletStatus 지갑 상태 정보
type WalletStatus struct {
	Currency            string `json:"currency"`              // 화폐 코드
	WalletState         string `json:"wallet_state"`          // 지갑 상태 (working: 정상, deleted: 삭제, unsupported: 미지원)
	BlockState          string `json:"block_state"`           // 블록 상태 (normal: 정상, delay: 지연)
	BlockHeight         int    `json:"block_height"`          // 블록 높이
	BlockUpdatedAt      string `json:"block_updated_at"`      // 블록 업데이트 시간
	BlockElapsedMinutes int    `json:"block_elapsed_minutes"` // 블록 경과 시간 (분)
	NetType             string `json:"net_type"`              // 네트워크 타입
	NetworkName         string `json:"network_name"`          // 네트워크명
}

// DepositWithdrawStatusResponse 입출금 현황 응답
type DepositWithdrawStatusResponse []WalletStatus

// DepositWithdrawStatus 입출금 현황 조회 (GET /status/wallet)
func (c *Client) DepositWithdrawStatus(ctx context.Context) (DepositWithdrawStatusResponse, error) {
	var result DepositWithdrawStatusResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/status/wallet", nil, &result)
	return result, err
}

// Network 네트워크별 수수료 정보
type Network struct {
	NetName                 string `json:"net_name"`                  // 네트워크명
	DepositFeeQuantity      string `json:"deposit_fee_quantity"`      // 입금 수수료
	DepositMinimumQuantity  string `json:"deposit_minimum_quantity"`  // 최소 입금량
	WithdrawFeeQuantity     string `json:"withdraw_fee_quantity"`     // 출금 수수료
	WithdrawMinimumQuantity string `json:"withdraw_minimum_quantity"` // 최소 출금량
	WithdrawRate            string `json:"withdraw_rate"`             // 정률 수수료율 (금액 기준 수수료면 null → 빈 문자열)
	WithdrawFeeMin          string `json:"withdraw_fee_min"`          // 정률 수수료 최소 금액 (없으면 null → 빈 문자열)
	WithdrawFeeMax          string `json:"withdraw_fee_max"`          // 정률 수수료 최대 금액 (없으면 null → 빈 문자열)
}

// FeeInfo 수수료 정보
type FeeInfo struct {
	Name     string    `json:"name"`     // 한글 자산명
	Currency string    `json:"currency"` // 화폐 코드
	Networks []Network `json:"networks"`
}

// GetDepositWithdrawFeeResponse 입출금 수수료 조회 응답
type GetDepositWithdrawFeeResponse []FeeInfo

// GetDepositWithdrawFee 입출금 수수료 조회 (GET /v2/fee/inout/{currency})
func (c *Client) GetDepositWithdrawFee(ctx context.Context, currency string) (GetDepositWithdrawFeeResponse, error) {
	var result GetDepositWithdrawFeeResponse
	err := c.DoQuery(ctx, http.MethodGet, false, "/v2/fee/inout/"+currency, nil, &result)
	return result, err
}

// ApiKey API 키 정보
type ApiKey struct {
	AccessKey string `json:"access_key"` // API 접근 키
	ExpireAt  string `json:"expire_at"`  // 만료 일시
}

// ListApiKeysResponse API 키 리스트 조회 응답
type ListApiKeysResponse []ApiKey

// ListApiKeys API 키 리스트 조회 (GET /api_keys)
func (c *Client) ListApiKeys(ctx context.Context) (ListApiKeysResponse, error) {
	var result ListApiKeysResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/api_keys", nil, &result)
	return result, err
}
