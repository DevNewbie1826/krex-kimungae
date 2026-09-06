package upbit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// FlexAmount 는 JSON 문자열("0.0005") 또는 숫자(0.0005) 토큰을 모두 수용해
// 문자열로 보존하는 타입이다. Upbit minimum_deposit_amount 는 공식 스키마(type: string)와
// 실제 응답(number)이 충돌하며 라이브 검증으로 숫자가 확인되었으므로 둘 다 안전하게 처리한다.
// 소수 금액을 문자열로 보존해 부동소수 정밀도 손실을 피한다.
type FlexAmount string

func (f *FlexAmount) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "null" || s == "" {
		*f = ""
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		*f = FlexAmount(str)
		return nil
	}
	// JSON 숫자 토큰: 원문을 그대로 보존(정밀도 유지)
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil {
		*f = FlexAmount(n.String())
		return nil
	}
	return fmt.Errorf("FlexAmount: %q 를 string/number 로 디코딩 불가", s)
}

func (f FlexAmount) String() string { return string(f) }

// GetDepositChanceRequest 입금 가능 정보 조회 요청 파라미터
type GetDepositChanceRequest struct {
	Currency string `json:"currency"` // 통화 코드
	NetType  string `json:"net_type"` // 네트워크 유형
}

// AvailableDepositInformationResponse 입금 가능 정보 조회 응답
type AvailableDepositInformationResponse struct {
	Currency                    string     `json:"currency"`                      // 통화 코드
	NetType                     string     `json:"net_type"`                      // 입금 네트워크 유형
	IsDepositPossible           bool       `json:"is_deposit_possible"`           // 입금 가능 여부
	DepositImpossibleReason     string     `json:"deposit_impossible_reason"`     // 입금 불가 이유
	MinimumDepositAmount        FlexAmount `json:"minimum_deposit_amount"`        // 최소 입금 수량 (string/number 모두 수용, 소수 정밀도 보존)
	MinimumDepositConfirmations int        `json:"minimum_deposit_confirmations"` // 최소 입금 컨펌 수
	DecimalPrecision            int        `json:"decimal_precision"`             // 입금 시 적용되는 소수점 자릿수
}

// GetDepositChance 디지털 자산 입금 가능 정보 조회 (GET /deposits/chance/coin)
func (c *Client) GetDepositChance(ctx context.Context, req *GetDepositChanceRequest) (*AvailableDepositInformationResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{
		"currency": req.Currency,
	}
	if req.NetType != "" {
		query["net_type"] = req.NetType
	}

	var response AvailableDepositInformationResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/chance/coin", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}
