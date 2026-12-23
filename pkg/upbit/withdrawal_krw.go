package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// WithdrawKrwRequest 원화 출금 요청 파라미터
type WithdrawKrwRequest struct {
	Amount        string `json:"amount"`          // 출금 금액
	TwoFactorType string `json:"two_factor_type"` // 2차 인증 수단
}

// WithdrawKrwResponse 원화 출금 응답
type WithdrawKrwResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	Uuid            string `json:"uuid"`             // 출금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	Txid            string `json:"txid"`             // 트랜잭션 ID
	State           string `json:"state"`            // 출금 처리 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 금액
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
	IsCancelable    bool   `json:"is_cancelable"`    // 출금 취소 가능 여부
	NetType         string `json:"net_type"`         // 출금 네트워크 유형
}

// WithdrawKrw 원화 출금 (POST /withdraws/krw)
func (c *Client) WithdrawKrw(ctx context.Context, req *WithdrawKrwRequest) (*WithdrawKrwResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"amount": req.Amount,
	}
	if req.TwoFactorType != "" {
		body["two_factor_type"] = req.TwoFactorType
	}

	var response WithdrawKrwResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/withdraws/krw", body, &response); err != nil {
		return nil, err
	}

	return &response, nil
}
