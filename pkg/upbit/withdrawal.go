package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// GetWithdrawalChanceRequest 출금 가능 정보 조회 요청 파라미터
type GetWithdrawalChanceRequest struct {
	Currency string `json:"currency"`           // 통화 코드
	NetType  string `json:"net_type,omitempty"` // 네트워크 유형 (Optional)
}

// AvailableWithdrawalInformationResponse 출금 가능 정보 조회 응답
type AvailableWithdrawalInformationResponse struct {
	MemberLevel   map[string]interface{} `json:"member_level"`   // 사용자 보안 등급 정보
	Currency      map[string]interface{} `json:"currency"`       // 통화 정보
	Account       map[string]interface{} `json:"account"`        // 자산 잔고 정보
	WithdrawLimit map[string]interface{} `json:"withdraw_limit"` // 출금 제약 조건
}

// GetWithdrawalChance 출금 가능 정보 조회 (GET /withdraws/chance)
func (c *Client) GetWithdrawalChance(ctx context.Context, req *GetWithdrawalChanceRequest) (*AvailableWithdrawalInformationResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{
		"currency": req.Currency,
	}
	if req.NetType != "" {
		query["net_type"] = req.NetType
	}

	var response AvailableWithdrawalInformationResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws/chance", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// GetWithdrawalRequest 개별 출금 조회 요청 파라미터
type GetWithdrawalRequest struct {
	Uuid     string `json:"uuid,omitempty"`     // 출금의 UUID (Optional)
	Txid     string `json:"txid,omitempty"`     // 출금의 트랜잭션 ID (Optional)
	Currency string `json:"currency,omitempty"` // 통화 코드 (Optional)
}

// GetWithdrawalResponse 개별 출금 조회 응답
type GetWithdrawalResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	Uuid            string `json:"uuid"`             // 출금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 출금 네트워크 유형
	Txid            string `json:"txid"`             // 트랜잭션 ID
	State           string `json:"state"`            // 출금 처리 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
	IsCancelable    bool   `json:"is_cancelable"`    // 출금 취소 가능 여부
}

// GetWithdrawal 개별 출금 조회 (GET /withdraw)
func (c *Client) GetWithdrawal(ctx context.Context, req *GetWithdrawalRequest) (*GetWithdrawalResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Uuid != "" {
		query["uuid"] = req.Uuid
	}
	if req.Txid != "" {
		query["txid"] = req.Txid
	}
	if req.Currency != "" {
		query["currency"] = req.Currency
	}

	var response GetWithdrawalResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraw", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// ListWithdrawalsRequest 출금 목록 조회 요청 파라미터
type ListWithdrawalsRequest struct {
	Currency string   `json:"currency,omitempty"` // 통화 코드 (Optional)
	State    string   `json:"state,omitempty"`    // 출금 처리 상태 (Optional)
	Uuids    []string `json:"uuids,omitempty"`    // UUID 목록 (Optional)
	Txids    []string `json:"txids,omitempty"`    // 트랜잭션 ID 목록 (Optional)
	Limit    int      `json:"limit,omitempty"`    // 요청 개수 (Optional)
	Page     int      `json:"page,omitempty"`     // 페이지 번호 (Optional)
	OrderBy  string   `json:"order_by,omitempty"` // 정렬 방식 (Optional)
	From     string   `json:"from,omitempty"`     // Pagination 커서 (Optional)
	To       string   `json:"to,omitempty"`       // Pagination 커서 (Optional)
}

// Withdrawal 출금 정보
type Withdrawal struct {
	Type            string `json:"type"`             // 입출금 종류
	Uuid            string `json:"uuid"`             // 출금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 출금 네트워크 유형
	Txid            string `json:"txid"`             // 트랜잭션 ID
	State           string `json:"state"`            // 출금 처리 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
	IsCancelable    bool   `json:"is_cancelable"`    // 출금 취소 가능 여부
}

// ListWithdrawals 출금 목록 조회 (GET /withdraws)
func (c *Client) ListWithdrawals(ctx context.Context, req *ListWithdrawalsRequest) ([]Withdrawal, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Currency != "" {
		query["currency"] = req.Currency
	}
	if req.State != "" {
		query["state"] = req.State
	}
	if len(req.Uuids) > 0 {
		query["uuids[]"] = req.Uuids
	}
	if len(req.Txids) > 0 {
		query["txids[]"] = req.Txids
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}
	if req.Page > 0 {
		query["page"] = req.Page
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}
	if req.From != "" {
		query["from"] = req.From
	}
	if req.To != "" {
		query["to"] = req.To
	}

	var withdrawals []Withdrawal
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws", query, &withdrawals); err != nil {
		return nil, err
	}

	return withdrawals, nil
}

// WithdrawalAddress 출금 허용 주소 정보
type WithdrawalAddress struct {
	Currency               string `json:"currency"`                 // 통화 코드
	NetType                string `json:"net_type"`                 // 출금 네트워크 유형
	NetworkName            string `json:"network_name"`             // 출금 네트워크 이름
	WithdrawAddress        string `json:"withdraw_address"`         // 출금 수신 주소
	SecondaryAddress       string `json:"secondary_address"`        // 2차 출금 주소
	BeneficiaryName        string `json:"beneficiary_name"`         // 수취 지갑 소유주명
	BeneficiaryCompanyName string `json:"beneficiary_company_name"` // 법인명
	BeneficiaryType        string `json:"beneficiary_type"`         // 계정주 타입
	ExchangeName           string `json:"exchange_name"`            // 거래소명
	WalletType             string `json:"wallet_type"`              // 개인 지갑 종류
}

// ListWithdrawalAddresses 출금 허용 주소 목록 조회 (GET /withdraws/coin_addresses)
func (c *Client) ListWithdrawalAddresses(ctx context.Context) ([]WithdrawalAddress, error) {
	var addresses []WithdrawalAddress
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws/coin_addresses", nil, &addresses); err != nil {
		return nil, err
	}

	return addresses, nil
}

// CancelWithdrawalRequest 출금 취소 요청 파라미터
type CancelWithdrawalRequest struct {
	Uuid string `json:"uuid"` // 취소할 출금의 UUID
}

// CancelWithdrawalResponse 출금 취소 응답
type CancelWithdrawalResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	Uuid            string `json:"uuid"`             // 출금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 출금 네트워크 유형
	Txid            string `json:"txid"`             // 트랜잭션 ID
	State           string `json:"state"`            // 출금 처리 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
	IsCancelable    bool   `json:"is_cancelable"`    // 출금 취소 가능 여부
}

// CancelWithdrawal 디지털 자산 출금 취소 (DELETE /withdraws/coin)
func (c *Client) CancelWithdrawal(ctx context.Context, req *CancelWithdrawalRequest) (*CancelWithdrawalResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{"uuid": req.Uuid}

	var response CancelWithdrawalResponse
	if err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/withdraws/coin", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// WithdrawRequest 디지털 자산 출금 요청 파라미터
type WithdrawRequest struct {
	Currency         string `json:"currency"`                    // 통화 코드
	NetType          string `json:"net_type"`                    // 네트워크 유형
	Amount           string `json:"amount"`                      // 출금 수량
	Address          string `json:"address"`                     // 출금 수신 주소
	SecondaryAddress string `json:"secondary_address,omitempty"` // 2차 출금 주소 (Optional)
	TransactionType  string `json:"transaction_type,omitempty"`  // 출금 유형 (Optional)
}

// WithdrawResponse 디지털 자산 출금 응답
type WithdrawResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	Uuid            string `json:"uuid"`             // 출금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 출금 네트워크 유형
	Txid            string `json:"txid"`             // 트랜잭션 ID
	State           string `json:"state"`            // 출금 처리 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 수량
	Fee             string `json:"fee"`              // 출금 수수료
	TransactionType string `json:"transaction_type"` // 출금 유형
	IsCancelable    bool   `json:"is_cancelable"`    // 출금 취소 가능 여부
}

// Withdraw 디지털 자산 출금 (POST /withdraws/coin)
func (c *Client) Withdraw(ctx context.Context, req *WithdrawRequest) (*WithdrawResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"currency": req.Currency,
		"net_type": req.NetType,
		"amount":   req.Amount,
		"address":  req.Address,
	}
	if req.SecondaryAddress != "" {
		body["secondary_address"] = req.SecondaryAddress
	}
	if req.TransactionType != "" {
		body["transaction_type"] = req.TransactionType
	}

	var response WithdrawResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/withdraws/coin", body, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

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
