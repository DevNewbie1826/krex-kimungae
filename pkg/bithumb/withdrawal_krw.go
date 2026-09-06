package bithumb

import (
	"context"
	"net/http"
)

// WithdrawKrwRequest 원화 출금 요청
type WithdrawKrwRequest struct {
	Amount        string `json:"amount"`          // 출금 원화 수량
	TwoFactorType string `json:"two_factor_type"` // 2차 인증 수단 (kakao: 카카오 인증)
}

// WithdrawKrwResponse 원화 출금 응답
type WithdrawKrwResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 출금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	Txid            string `json:"txid"`             // 출금의 트랜잭션 아이디
	State           string `json:"state"`            // 출금 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 금액/수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
}

// WithdrawKrw 원화 출금하기 (POST /withdraws/krw)
func (c *Client) WithdrawKrw(ctx context.Context, req WithdrawKrwRequest) (*WithdrawKrwResponse, error) {
	params := map[string]any{
		"amount":          req.Amount,
		"two_factor_type": req.TwoFactorType,
	}

	var result WithdrawKrwResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/withdraws/krw", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// KrwWithdrawal 원화 출금 정보
type KrwWithdrawal struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 출금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	Txid            string `json:"txid"`             // 출금의 트랜잭션 아이디
	State           string `json:"state"`            // 출금 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 금액/수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
}

// ListKrwWithdrawalsRequest 원화 출금 리스트 조회 요청
type ListKrwWithdrawalsRequest struct {
	State   string   `json:"state"`    // 출금 상태 (Optional)
	UUIDs   []string `json:"uuids"`    // 출금 UUID의 목록 (Optional)
	Txids   []string `json:"txids"`    // 출금 TXID의 목록 (Optional)
	Page    int      `json:"page"`     // 페이지 수 (Optional)
	Limit   int      `json:"limit"`    // 개수 제한 (Optional)
	OrderBy string   `json:"order_by"` // 정렬방식 (Optional)
}

// ListKrwWithdrawalsResponse 원화 출금 리스트 조회 응답
type ListKrwWithdrawalsResponse []KrwWithdrawal

// ListKrwWithdrawals 원화 출금 리스트 조회 (GET /withdraws/krw)
func (c *Client) ListKrwWithdrawals(ctx context.Context, req ListKrwWithdrawalsRequest) (ListKrwWithdrawalsResponse, error) {
	query := make(map[string]any)
	if req.State != "" {
		query["state"] = req.State
	}
	if len(req.UUIDs) > 0 {
		query["uuids[]"] = req.UUIDs
	}
	if len(req.Txids) > 0 {
		query["txids[]"] = req.Txids
	}
	if req.Page > 0 {
		query["page"] = req.Page
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}

	var result ListKrwWithdrawalsResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws/krw", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}
