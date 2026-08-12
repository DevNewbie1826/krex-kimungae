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
	// JSON 문자열 토큰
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

// GetDepositRequest 개별 입금 조회 요청 파라미터
type GetDepositRequest struct {
	Currency string `json:"currency,omitempty"` // 통화 코드 (Optional)
	Uuid     string `json:"uuid,omitempty"`     // 입금의 UUID (Optional)
	Txid     string `json:"txid,omitempty"`     // 입금의 트랜잭션 ID (Optional)
}

// GetDepositResponse 개별 입금 조회 응답
type GetDepositResponse struct {
	Type            string `json:"type"`             // 입금 종류
	Uuid            string `json:"uuid"`             // 입금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 입금 네트워크 유형
	Txid            string `json:"txid"`             // 입금 트랜잭션 ID
	State           string `json:"state"`            // 입금 처리 상태
	CreatedAt       string `json:"created_at"`       // 입금 요청 시각 (KST)
	DoneAt          string `json:"done_at"`          // 입금 완료 시각 (KST)
	Amount          string `json:"amount"`           // 입금 금액
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// GetDeposit 개별 입금 조회 (GET /deposit)
func (c *Client) GetDeposit(ctx context.Context, req *GetDepositRequest) (*GetDepositResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Currency != "" {
		query["currency"] = req.Currency
	}
	if req.Uuid != "" {
		query["uuid"] = req.Uuid
	}
	if req.Txid != "" {
		query["txid"] = req.Txid
	}

	var response GetDepositResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposit", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// ListDepositsRequest 입금 목록 조회 요청 파라미터
type ListDepositsRequest struct {
	Currency string   `json:"currency,omitempty"` // 통화 코드 (Optional)
	State    string   `json:"state,omitempty"`    // 입금 처리 상태 (Optional)
	Uuids    []string `json:"uuids,omitempty"`    // UUID 목록 (Optional)
	Txids    []string `json:"txids,omitempty"`    // 트랜잭션 ID 목록 (Optional)
	Limit    int      `json:"limit,omitempty"`    // 요청 개수 (Optional)
	Page     int      `json:"page,omitempty"`     // 페이지 번호 (Optional)
	OrderBy  string   `json:"order_by,omitempty"` // 정렬 방식 (Optional)
	From     string   `json:"from,omitempty"`     // Pagination 커서 (Optional)
	To       string   `json:"to,omitempty"`       // Pagination 커서 (Optional)
}

// Deposit 입금 정보
type Deposit struct {
	Type            string `json:"type"`             // 입금 종류
	Uuid            string `json:"uuid"`             // 입금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 입금 네트워크 유형
	Txid            string `json:"txid"`             // 입금 트랜잭션 ID
	State           string `json:"state"`            // 입금 처리 상태
	CreatedAt       string `json:"created_at"`       // 입금 요청 시각 (KST)
	DoneAt          string `json:"done_at"`          // 입금 완료 시각 (KST)
	Amount          string `json:"amount"`           // 입금 금액
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// ListDeposits 입금 목록 조회 (GET /deposits)
func (c *Client) ListDeposits(ctx context.Context, req *ListDepositsRequest) ([]Deposit, error) {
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

	var deposits []Deposit
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits", query, &deposits); err != nil {
		return nil, err
	}

	return deposits, nil
}

// GetDepositAddressRequest 개별 입금 주소 조회 요청 파라미터
type GetDepositAddressRequest struct {
	Currency string `json:"currency"` // 통화 코드
	NetType  string `json:"net_type"` // 네트워크 유형
}

// GetDepositAddressResponse 개별 입금 주소 조회 응답
type GetDepositAddressResponse struct {
	Currency         string `json:"currency"`          // 통화 코드
	NetType          string `json:"net_type"`          // 입금 네트워크 유형
	DepositAddress   string `json:"deposit_address"`   // 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 출금 주소
}

// GetDepositAddress 개별 입금 주소 조회 (GET /deposits/coin_address)
func (c *Client) GetDepositAddress(ctx context.Context, req *GetDepositAddressRequest) (*GetDepositAddressResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{
		"currency": req.Currency,
	}
	if req.NetType != "" {
		query["net_type"] = req.NetType
	}

	var response GetDepositAddressResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/coin_address", query, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// DepositAddress 입금 주소 정보
type DepositAddress struct {
	Currency         string `json:"currency"`          // 통화 코드
	NetType          string `json:"net_type"`          // 입금 네트워크 유형
	DepositAddress   string `json:"deposit_address"`   // 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 출금 주소
}

// ListDepositAddresses 입금 주소 목록 조회 (GET /deposits/coin_addresses)
func (c *Client) ListDepositAddresses(ctx context.Context) ([]DepositAddress, error) {
	var addresses []DepositAddress
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/deposits/coin_addresses", nil, &addresses); err != nil {
		return nil, err
	}

	return addresses, nil
}

// CreateDepositAddressRequest 입금 주소 생성 요청 파라미터
type CreateDepositAddressRequest struct {
	Currency string `json:"currency"` // 통화 코드
	NetType  string `json:"net_type"` // 네트워크 유형
}

// CreateDepositAddressResponse 입금 주소 생성 응답
type CreateDepositAddressResponse struct {
	Currency         string `json:"currency"`          // 통화 코드
	NetType          string `json:"net_type"`          // 입금 네트워크 유형
	DepositAddress   string `json:"deposit_address"`   // 입금 주소
	SecondaryAddress string `json:"secondary_address"` // 2차 출금 주소
}

// CreateDepositAddress 입금 주소 생성 요청 (POST /deposits/generate_coin_address)
func (c *Client) CreateDepositAddress(ctx context.Context, req *CreateDepositAddressRequest) (*CreateDepositAddressResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"currency": req.Currency,
	}
	if req.NetType != "" {
		body["net_type"] = req.NetType
	}

	var response CreateDepositAddressResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/deposits/generate_coin_address", body, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

// DepositKrwRequest 원화 입금 요청 파라미터
type DepositKrwRequest struct {
	Amount        string `json:"amount"`          // 입금 금액
	TwoFactorType string `json:"two_factor_type"` // 2차 인증 수단
}

// DepositKrwResponse 원화 입금 응답
type DepositKrwResponse struct {
	Type            string `json:"type"`             // 입금 종류
	Uuid            string `json:"uuid"`             // 입금의 UUID
	Currency        string `json:"currency"`         // 통화 코드
	NetType         string `json:"net_type"`         // 입금 네트워크 유형
	Txid            string `json:"txid"`             // 입금 트랜잭션 ID
	State           string `json:"state"`            // 입금 처리 상태
	CreatedAt       string `json:"created_at"`       // 입금 요청 시각 (KST)
	DoneAt          string `json:"done_at"`          // 입금 완료 시각 (KST)
	Amount          string `json:"amount"`           // 입금 금액
	Fee             string `json:"fee"`              // 입금 수수료
	TransactionType string `json:"transaction_type"` // 입금 유형
}

// DepositKrw 원화 입금 (POST /deposits/krw)
func (c *Client) DepositKrw(ctx context.Context, req *DepositKrwRequest) (*DepositKrwResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	body := map[string]any{
		"amount": req.Amount,
	}
	if req.TwoFactorType != "" {
		body["two_factor_type"] = req.TwoFactorType
	}

	var response DepositKrwResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/deposits/krw", body, &response); err != nil {
		return nil, err
	}

	return &response, nil
}
