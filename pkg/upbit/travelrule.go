package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// Vasp 계정주 확인 서비스 지원 거래소 정보
type Vasp struct {
	VaspName     string `json:"vasp_name"`    // 거래소 이름
	VaspUuid     string `json:"vasp_uuid"`    // 거래소의 UUID
	Depositable  bool   `json:"depositable"`  // 업비트로 입금 반영 가능 여부
	Withdrawable bool   `json:"withdrawable"` // 해당 VASP로 출금 가능 여부
}

// ListTravelruleVasps 계정주 확인 서비스 지원 거래소 목록 조회 (GET /travel_rule/vasps)
func (c *Client) ListTravelruleVasps(ctx context.Context) ([]Vasp, error) {
	var vasps []Vasp
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/travel_rule/vasps", nil, &vasps); err != nil {
		return nil, err
	}
	return vasps, nil
}

// VerifyTravelruleByTxidRequest 입금 TxID로 계정주 검증 요청 파라미터
type VerifyTravelruleByTxidRequest struct {
	VaspUuid string `json:"vasp_uuid"` // 상대 거래소의 UUID
	Txid     string `json:"txid"`      // 검증할 입금의 트랜잭션 ID
	Currency string `json:"currency"`  // 통화 코드
	NetType  string `json:"net_type"`  // 네트워크 유형
}

// VerifyTravelruleByTxidResponse 입금 TxID로 계정주 검증 응답
type VerifyTravelruleByTxidResponse struct {
	DepositUuid        string `json:"deposit_uuid"`        // 입금의 UUID
	VerificationResult string `json:"verification_result"` // 검증 결과
	DepositState       string `json:"deposit_state"`       // 입금 처리 상태
}

// VerifyTravelruleByTxid 입금 TxID로 계정주 검증 요청 (POST /travel_rule/deposit/txid)
func (c *Client) VerifyTravelruleByTxid(ctx context.Context, req *VerifyTravelruleByTxidRequest) (*VerifyTravelruleByTxidResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"vasp_uuid": req.VaspUuid,
		"txid":      req.Txid,
		"currency":  req.Currency,
		"net_type":  req.NetType,
	}

	var response VerifyTravelruleByTxidResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/travel_rule/deposit/txid", body, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// VerifyTravelruleByUuidRequest 입금 UUID로 계정주 검증 요청 파라미터
type VerifyTravelruleByUuidRequest struct {
	DepositUuid string `json:"deposit_uuid"` // 입금의 UUID
	VaspUuid    string `json:"vasp_uuid"`    // 상대 거래소의 UUID
}

// VerifyTravelruleByUuidResponse 입금 UUID로 계정주 검증 응답
type VerifyTravelruleByUuidResponse struct {
	DepositUuid        string `json:"deposit_uuid"`        // 입금의 UUID
	DepositState       string `json:"deposit_state"`       // 입금 처리 상태
	VerificationResult string `json:"verification_result"` // 검증 결과
}

// VerifyTravelruleByUuid 입금 UUID로 계정주 검증 요청 (POST /travel_rule/deposit/uuid)
func (c *Client) VerifyTravelruleByUuid(ctx context.Context, req *VerifyTravelruleByUuidRequest) (*VerifyTravelruleByUuidResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"deposit_uuid": req.DepositUuid,
		"vasp_uuid":    req.VaspUuid,
	}

	var response VerifyTravelruleByUuidResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/travel_rule/deposit/uuid", body, &response); err != nil {
		return nil, err
	}
	return &response, nil
}
