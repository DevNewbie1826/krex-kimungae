package bithumb

import (
	"context"
	"net/http"
)

// AvailableWithdrawInformationRequest 출금 가능 정보 요청
type AvailableWithdrawInformationRequest struct {
	Currency string `json:"currency"` // 화폐를 의미하는 영문 대문자 코드
	NetType  string `json:"net_type"` // 출금 네트워크
}

// AvailableWithdrawInformationResponse 출금 가능 정보 응답
type AvailableWithdrawInformationResponse struct {
	MemberLevel   map[string]interface{} `json:"member_level"`
	Currency      map[string]interface{} `json:"currency"`
	Account       map[string]interface{} `json:"account"`
	WithdrawLimit map[string]interface{} `json:"withdraw_limit"`
}

// AvailableWithdrawInformation 출금 가능 정보 조회 (GET /withdraws/chance)
func (c *Client) AvailableWithdrawInformation(ctx context.Context, req AvailableWithdrawInformationRequest) (*AvailableWithdrawInformationResponse, error) {
	query := map[string]any{
		"currency": req.Currency,
		"net_type": req.NetType,
	}

	var result AvailableWithdrawInformationResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws/chance", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// AllowedWithdrawAddress 출금 허용 주소 정보
type AllowedWithdrawAddress struct {
	Currency         string `json:"currency"`
	NetType          string `json:"net_type"`
	NetworkName      string `json:"network_name"`
	WithdrawAddress  string `json:"withdraw_address"`
	SecondaryAddress string `json:"secondary_address"`
	ExchangeName     string `json:"exchange_name"`
	OwnerType        string `json:"owner_type"`
	OwnerKoName      string `json:"owner_ko_name"`
	OwnerEnName      string `json:"owner_en_name"`
	OwnerCorpKoName  string `json:"owner_corp_ko_name"`
	OwnerCorpEnName  string `json:"owner_corp_en_name"`
}

// ListAllowedWithdrawAddressesResponse 출금 허용 주소 리스트 조회 응답
type ListAllowedWithdrawAddressesResponse []AllowedWithdrawAddress

// ListAllowedWithdrawAddresses 출금 허용 주소 리스트 조회 (GET /withdraws/coin_addresses)
func (c *Client) ListAllowedWithdrawAddresses(ctx context.Context) (ListAllowedWithdrawAddressesResponse, error) {
	var result ListAllowedWithdrawAddressesResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws/coin_addresses", nil, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// GetIndividualWithdrawRequest 개별 출금 조회 요청
type GetIndividualWithdrawRequest struct {
	Currency string `json:"currency"` // 화폐를 의미하는 영문 대문자 코드
	UUID     string `json:"uuid"`     // 출금 UUID (Optional)
	Txid     string `json:"txid"`     // 출금 TXID (Optional)
}

// GetIndividualWithdrawResponse 개별 출금 조회 응답
type GetIndividualWithdrawResponse struct {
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

// GetIndividualWithdraw 개별 출금 조회 (GET /withdraw)
func (c *Client) GetIndividualWithdraw(ctx context.Context, req GetIndividualWithdrawRequest) (*GetIndividualWithdrawResponse, error) {
	query := map[string]any{
		"currency": req.Currency,
	}
	if req.UUID != "" {
		query["uuid"] = req.UUID
	}
	if req.Txid != "" {
		query["txid"] = req.Txid
	}

	var result GetIndividualWithdrawResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraw", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// Withdrawal 출금 정보
type Withdrawal struct {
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

// ListWithdrawalsRequest 코인 출금 리스트 조회 요청
type ListWithdrawalsRequest struct {
	Currency string   `json:"currency"` // 화폐를 의미하는 영문 대문자 코드 (Optional)
	State    string   `json:"state"`    // 출금 상태 (Optional)
	UUIDs    []string `json:"uuids"`    // 출금 UUID의 목록 (Optional)
	Txids    []string `json:"txids"`    // 출금 TXID의 목록 (Optional)
	Page     int      `json:"page"`     // 페이지 수 (Optional)
	Limit    int      `json:"limit"`    // 개수 제한 (Optional)
	OrderBy  string   `json:"order_by"` // 정렬방식 (Optional)
}

// ListWithdrawalsResponse 코인 출금 리스트 조회 응답
type ListWithdrawalsResponse []Withdrawal

// ListWithdrawals 코인 출금 리스트 조회 (GET /withdraws)
func (c *Client) ListWithdrawals(ctx context.Context, req ListWithdrawalsRequest) (ListWithdrawalsResponse, error) {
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

	var result ListWithdrawalsResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/withdraws", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// WithdrawDigitalAssetRequest 가상 자산 출금 요청
type WithdrawDigitalAssetRequest struct {
	Currency           string `json:"currency"`              // 화폐를 의미하는 영문 대문자 코드
	NetType            string `json:"net_type"`              // 출금 네트워크
	Amount             string `json:"amount"`                // 출금 디지털 자산 수량
	Address            string `json:"address"`               // 출금 지갑 주소
	SecondaryAddress   string `json:"secondary_address"`     // 2차 출금주소 (필요한 디지털 자산에 한해서)
	ExchangeName       string `json:"exchange_name"`         // 출금 거래소명(영문)
	ReceiverType       string `json:"receiver_type"`         // 수취인 개인/법인 여부
	ReceiverKoName     string `json:"receiver_ko_name"`      // 수취인 국문명(개인 : 개인 국문명, 법인 : 법인 대표자 국문명)
	ReceiverEnName     string `json:"receiver_en_name"`      // 수취인 영문명(개인 : 개인 영문명, 법인 : 법인 대표자 영문명)
	ReceiverCorpKoName string `json:"receiver_corp_ko_name"` // 법인 국문명(수취인 법인인 경우 필수)
	ReceiverCorpEnName string `json:"receiver_corp_en_name"` // 법인 영문명(수취인 법인인 경우 필수)
}

// WithdrawDigitalAssetResponse 가상 자산 출금 응답
type WithdrawDigitalAssetResponse struct {
	Type            string `json:"type"`             // 입출금 종류
	UUID            string `json:"uuid"`             // 출금의 고유 아이디
	Currency        string `json:"currency"`         // 화폐를 의미하는 영문 대문자 코드
	NetType         string `json:"net_type"`         // 네트워크 타입
	State           string `json:"state"`            // 출금 상태
	CreatedAt       string `json:"created_at"`       // 출금 생성 시간
	DoneAt          string `json:"done_at"`          // 출금 완료 시간
	Amount          string `json:"amount"`           // 출금 금액/수량
	Fee             string `json:"fee"`              // 출금 수수료
	KrwAmount       string `json:"krw_amount"`       // 원화 환산 금액
	TransactionType string `json:"transaction_type"` // 출금 유형
	Txid            string `json:"txid"`             // 트랜잭션 아이디
}

// WithdrawDigitalAsset 가상 자산 출금하기 (POST /withdraws/coin)
func (c *Client) WithdrawDigitalAsset(ctx context.Context, req WithdrawDigitalAssetRequest) (*WithdrawDigitalAssetResponse, error) {
	params := map[string]any{
		"currency":              req.Currency,
		"net_type":              req.NetType,
		"amount":                req.Amount,
		"address":               req.Address,
		"secondary_address":     req.SecondaryAddress,
		"exchange_name":         req.ExchangeName,
		"receiver_type":         req.ReceiverType,
		"receiver_ko_name":      req.ReceiverKoName,
		"receiver_en_name":      req.ReceiverEnName,
		"receiver_corp_ko_name": req.ReceiverCorpKoName,
		"receiver_corp_en_name": req.ReceiverCorpEnName,
	}

	var result WithdrawDigitalAssetResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/withdraws/coin", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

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
