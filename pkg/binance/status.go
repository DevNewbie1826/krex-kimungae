package binance

import (
	"context"
	"net/http"
)

// SystemStatus 는 거래소 시스템 상태입니다. (GET /sapi/v1/system/status)
type SystemStatus struct {
	Status int    `json:"status"` // 0: 정상, 1: 유지보수
	Msg    string `json:"msg"`    // 상태 메시지 (없을 수 있음)
}

// GetServiceStatus 는 거래소 시스템 상태를 조회합니다. (GET /sapi/v1/system/status)
// Upbit 의 GetServiceStatus(지갑 상태 목록)에 대응하는 Binance 방식입니다.
func (c *Client) GetServiceStatus(ctx context.Context) (*SystemStatus, error) {
	var status SystemStatus
	if err := c.DoQuery(ctx, http.MethodGet, false, "/sapi/v1/system/status", nil, &status); err != nil {
		return nil, err
	}

	return &status, nil
}

// ApiKeyPermissions 는 API Key 권한 정보입니다. (GET /sapi/v1/account/apiRestrictions)
type ApiKeyPermissions struct {
	IPRestrict                   bool  `json:"ipRestrict"`                   // IP 제한 사용 여부
	CreateTime                   int64 `json:"createTime"`                   // 키 생성 시각 (ms)
	EnableReading                bool  `json:"enableReading"`                // 읽기 권한
	EnableWithdrawals            bool  `json:"enableWithdrawals"`            // 출금 권한
	EnableInternalTransfer       bool  `json:"enableInternalTransfer"`       // 내부 이체 권한
	EnableMargin                 bool  `json:"enableMargin"`                 // 마진 권한
	EnableFutures                bool  `json:"enableFutures"`                // 선물 권한
	PermitsUniversalTransfer     bool  `json:"permitsUniversalTransfer"`     // 유니버설 이체 권한
	EnableVanillaOptions         bool  `json:"enableVanillaOptions"`         // 옵션 권한
	EnableFixApiTrade            bool  `json:"enableFixApiTrade"`            // FIX API 거래 권한
	EnableFixReadOnly            bool  `json:"enableFixReadOnly"`            // FIX 읽기 전용 권한
	EnableSpotAndMarginTrading   bool  `json:"enableSpotAndMarginTrading"`   // 현물/마진 거래 권한
	EnablePortfolioMarginTrading bool  `json:"enablePortfolioMarginTrading"` // 포트폴리오 마진 권한
}

// ListApiKeys 는 현재 API Key 의 권한 목록을 조회합니다. (GET /sapi/v1/account/apiRestrictions)
// Upbit 의 ListApiKeys 와 이름은 같지만, Binance 는 키 목록 대신 현재 키의 권한을 반환합니다.
// 응답이 단일 객체이므로 길이 1인 슬라이스로 감싸 반환합니다.
func (c *Client) ListApiKeys(ctx context.Context) ([]ApiKeyPermissions, error) {
	var perms ApiKeyPermissions
	if err := c.DoQuery(ctx, http.MethodGet, true, "/sapi/v1/account/apiRestrictions", nil, &perms); err != nil {
		return nil, err
	}

	return []ApiKeyPermissions{perms}, nil
}
