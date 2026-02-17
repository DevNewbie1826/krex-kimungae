package upbit

import (
	"context"
	"net/http"
)

// WalletStatus 입출금 서비스 상태 정보
type WalletStatus struct {
	Currency            string `json:"currency"`              // 통화 코드
	WalletState         string `json:"wallet_state"`          // 입출금 상태
	BlockState          string `json:"block_state"`           // 블록체인 네트워크 상태
	BlockHeight         int    `json:"block_height"`          // 현재 블록 높이
	BlockUpdatedAt      string `json:"block_updated_at"`      // 마지막 블록 업데이트 시각 (UTC)
	BlockElapsedMinutes int    `json:"block_elapsed_minutes"` // 마지막 블록 업데이트 후 경과 시간 (분)
	NetType             string `json:"net_type"`              // 입출금 네트워크 유형
	NetworkName         string `json:"network_name"`          // 입출금 네트워크 이름
}

// GetServiceStatus 입출금 서비스 상태 조회 (GET /status/wallet)
func (c *Client) GetServiceStatus(ctx context.Context) ([]WalletStatus, error) {
	var statuses []WalletStatus
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/status/wallet", nil, &statuses)
	return statuses, err
}

// ApiKey API Key 정보
type ApiKey struct {
	AccessKey string `json:"access_key"` // API Key의 Access Key
	ExpireAt  string `json:"expire_at"`  // Access Key의 Deprecated 일시 (KST)
}

// ListApiKeys API Key 목록 조회 (GET /api_keys)
func (c *Client) ListApiKeys(ctx context.Context) ([]ApiKey, error) {
	var apiKeys []ApiKey
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/api_keys", nil, &apiKeys)
	return apiKeys, err
}
