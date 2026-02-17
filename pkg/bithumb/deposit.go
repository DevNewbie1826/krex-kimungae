package bithumb

import (
	"context"
	"net/http"
)

// CreateDepositAddressRequest 입금 주소 생성 요청
type CreateDepositAddressRequest struct {
	Currency string `json:"currency"` // 화폐를 의미하는 영문 대문자 코드
	NetType  string `json:"net_type"` // 입금 네트워크
}

// CreateDepositAddressResponse 입금 주소 생성 응답
type CreateDepositAddressResponse struct {
	Currency         string `json:"currency"`          // 화폐를 의미하는 영문 대문자 코드
	NetType          string `json:"net_type"`          // 입금 네트워크
	DepositAddress   string `json:"deposit_address"`   // 생성된 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 입금 주소 (일부 코인의 경우 필요)
}

// CreateDepositAddress 입금 주소 생성 요청 (POST /deposits/generate_coin_address)
func (c *Client) CreateDepositAddress(ctx context.Context, req CreateDepositAddressRequest) (*CreateDepositAddressResponse, error) {
	params := map[string]any{
		"currency": req.Currency,
		"net_type": req.NetType,
	}

	var result CreateDepositAddressResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/deposits/generate_coin_address", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// GetIndividualDepositAddressRequest 개별 입금 주소 조회 요청
type GetIndividualDepositAddressRequest struct {
	Currency string `json:"currency"` // 화폐를 의미하는 영문 대문자 코드
	NetType  string `json:"net_type"` // 입금 네트워크
}

// GetIndividualDepositAddressResponse 개별 입금 주소 조회 응답
type GetIndividualDepositAddressResponse struct {
	Currency         string `json:"currency"`          // 화폐를 의미하는 영문 대문자 코드
	NetType          string `json:"net_type"`          // 입금 네트워크
	DepositAddress   string `json:"deposit_address"`   // 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 입금 주소 (일부 코인의 경우 필요)
}

// GetIndividualDepositAddress 개별 입금 주소 조회 (GET /deposits/coin_address)
func (c *Client) GetIndividualDepositAddress(ctx context.Context, req GetIndividualDepositAddressRequest) (*GetIndividualDepositAddressResponse, error) {
	query := map[string]any{
		"currency": req.Currency,
		"net_type": req.NetType,
	}

	var result GetIndividualDepositAddressResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/coin_address", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// DepositAddressInfo 입금 주소 정보
type DepositAddressInfo struct {
	Currency         string `json:"currency"`          // 화폐 코드
	NetType          string `json:"net_type"`          // 네트워크 타입
	DepositAddress   string `json:"deposit_address"`   // 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 입금 주소 (일부 코인의 경우 필요)
}

// ListAllDepositAddressesResponse 전체 입금 주소 조회 응답
type ListAllDepositAddressesResponse []DepositAddressInfo

// ListAllDepositAddresses 전체 입금 주소 조회 (GET /deposits/coin_addresses)
func (c *Client) ListAllDepositAddresses(ctx context.Context) (ListAllDepositAddressesResponse, error) {
	var result ListAllDepositAddressesResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/coin_addresses", nil, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// GetIndividualDepositRequest 개별 입금 조회 요청
type GetIndividualDepositRequest struct {
	Currency string `json:"currency"` // 화폐를 의미하는 영문 대문자 코드
	UUID     string `json:"uuid"`     // 개별 입금의 UUID (Optional)
	Txid     string `json:"txid"`     // 개별 입금의 TXID (Optional)
}

// GetIndividualDepositResponse 개별 입금 조회 응답
type GetIndividualDepositResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 입금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	Txid            string `json:"txid"`             // 입금의 트랜잭션 아이디
	State           string `json:"state"`            // 입금 상태
	CreatedAt       string `json:"created_at"`       // 입금 생성 시간
	DoneAt          string `json:"done_at"`          // 입금 완료 시간
	Amount          string `json:"amount"`           // 입금 금액/수량
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// GetIndividualDeposit 개별 입금 조회 (GET /deposit)
func (c *Client) GetIndividualDeposit(ctx context.Context, req GetIndividualDepositRequest) (*GetIndividualDepositResponse, error) {
	query := map[string]any{
		"currency": req.Currency,
	}
	if req.UUID != "" {
		query["uuid"] = req.UUID
	}
	if req.Txid != "" {
		query["txid"] = req.Txid
	}

	var result GetIndividualDepositResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposit", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// Deposit 입금 정보
type Deposit struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 입금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	Txid            string `json:"txid"`             // 입금의 트랜잭션 아이디
	State           string `json:"state"`            // 입금 상태
	CreatedAt       string `json:"created_at"`       // 입금 생성 시간
	DoneAt          string `json:"done_at"`          // 입금 완료 시간
	Amount          string `json:"amount"`           // 입금 금액/수량
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// ListDepositsRequest 코인 입금 리스트 조회 요청
type ListDepositsRequest struct {
	Currency string   `json:"currency"` // 화폐를 의미하는 영문 대문자 코드 (Optional)
	State    string   `json:"state"`    // 입금 상태 (Optional)
	UUIDs    []string `json:"uuids"`    // 입금 UUID의 목록 (Optional)
	Txids    []string `json:"txids"`    // 입금 TXID의 목록 (Optional)
	Page     int      `json:"page"`     // 페이지 수 (Optional)
	Limit    int      `json:"limit"`    // 개수 제한 (Optional)
	OrderBy  string   `json:"order_by"` // 정렬방식 (Optional)
}

// ListDepositsResponse 코인 입금 리스트 조회 응답
type ListDepositsResponse []Deposit

// ListDeposits 코인 입금 리스트 조회 (GET /deposits)
func (c *Client) ListDeposits(ctx context.Context, req ListDepositsRequest) (ListDepositsResponse, error) {
	query := make(map[string]any)
	if req.Currency != "" {
		query["currency"] = req.Currency
	}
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

	var result ListDepositsResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// DepositKrwRequest 원화 입금 요청
type DepositKrwRequest struct {
	Amount        string `json:"amount"`          // 입금액
	TwoFactorType string `json:"two_factor_type"` // 2차 인증 수단 (kakao: 카카오 인증)
}

// DepositKrwResponse 원화 입금 응답
type DepositKrwResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 입금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	Txid            string `json:"txid"`             // 입금의 트랜잭션 아이디
	State           string `json:"state"`            // 입금 상태
	CreatedAt       string `json:"created_at"`       // 입금 생성 시간
	DoneAt          string `json:"done_at"`          // 입금 완료 시간
	Amount          string `json:"amount"`           // 입금 금액/수량
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형 (default: 일반입금)
}

// DepositKrw 원화 입금하기 (POST /deposits/krw)
func (c *Client) DepositKrw(ctx context.Context, req DepositKrwRequest) (*DepositKrwResponse, error) {
	params := map[string]any{
		"amount":          req.Amount,
		"two_factor_type": req.TwoFactorType,
	}

	var result DepositKrwResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/deposits/krw", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// KrwDeposit 원화 입금 정보
type KrwDeposit struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 입금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	Txid            string `json:"txid"`             // 입금의 트랜잭션 아이디
	State           string `json:"state"`            // 입금 상태
	CreatedAt       string `json:"created_at"`       // 입금 생성 시간
	DoneAt          string `json:"done_at"`          // 입금 완료 시간
	Amount          string `json:"amount"`           // 입금 금액/수량
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// ListKrwDepositsRequest 원화 입금 리스트 조회 요청
type ListKrwDepositsRequest struct {
	State   string   `json:"state"`    // 입금 상태 (Optional)
	UUIDs   []string `json:"uuids"`    // 입금 UUID의 목록 (Optional)
	Txids   []string `json:"txids"`    // 입금 TXID의 목록 (Optional)
	Page    int      `json:"page"`     // 페이지 수 (Optional)
	Limit   int      `json:"limit"`    // 개수 제한 (Optional)
	OrderBy string   `json:"order_by"` // 정렬방식 (Optional)
}

// ListKrwDepositsResponse 원화 입금 리스트 조회 응답
type ListKrwDepositsResponse []KrwDeposit

// ListKrwDeposits 원화 입금 리스트 조회 (GET /deposits/krw)
func (c *Client) ListKrwDeposits(ctx context.Context, req ListKrwDepositsRequest) (ListKrwDepositsResponse, error) {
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

	var result ListKrwDepositsResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/krw", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}
