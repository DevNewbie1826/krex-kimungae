package upbit

import (
	"context"
	"fmt"
	"net/http"
)

// ============================================================
// 공통 구조체
// ============================================================

// Order 주문 공통 정보
type Order struct {
	Market          string      `json:"market"`           // 페어(거래쌍)의 코드
	Uuid            string      `json:"uuid"`             // 주문의 유일 식별자
	Side            string      `json:"side"`             // 주문 방향 (bid: 매수, ask: 매도)
	OrdType         string      `json:"ord_type"`         // 주문 유형 (limit, price, market, best)
	Price           string      `json:"price"`            // 주문 단가 또는 총액
	State           string      `json:"state"`            // 주문 상태 (wait, watch, done, cancel)
	CreatedAt       string      `json:"created_at"`       // 주문 생성 시각 (KST 기준)
	Volume          string      `json:"volume"`           // 주문 요청 수량
	RemainingVolume string      `json:"remaining_volume"` // 체결 후 남은 주문 양
	ExecutedVolume  string      `json:"executed_volume"`  // 체결된 양
	ExecutedFunds   string      `json:"executed_funds"`   // 현재까지 체결된 금액
	ReservedFee     string      `json:"reserved_fee"`     // 수수료로 예약된 비용
	RemainingFee    string      `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string      `json:"paid_fee"`         // 사용된 수수료
	Locked          string      `json:"locked"`           // 거래에 사용 중인 비용
	TimeInForce     string      `json:"time_in_force"`    // 주문 체결 옵션 (fok, ioc, post_only)
	Identifier      string      `json:"identifier"`       // 클라이언트 지정 주문 식별자
	SmpType         string      `json:"smp_type"`         // 자전거래 체결 방지 모드
	PreventedVolume string      `json:"prevented_volume"` // SMP로 취소된 수량
	PreventedLocked string      `json:"prevented_locked"` // SMP로 해제된 자산
	TradesCount     int         `json:"trades_count"`     // 주문에 대한 체결 건수
	Trades          []TradeInfo `json:"trades"`           // 주문의 체결 목록
}

// TradeInfo 주문 체결 정보
type TradeInfo struct {
	Market    string `json:"market"`     // 페어(거래쌍)의 코드
	Uuid      string `json:"uuid"`       // 체결의 유일 식별자
	Price     string `json:"price"`      // 체결 가격
	Volume    string `json:"volume"`     // 체결 수량
	Funds     string `json:"funds"`      // 체결 금액
	Trend     string `json:"trend"`      // 체결 추세
	CreatedAt string `json:"created_at"` // 체결 시각
	Side      string `json:"side"`       // 주문 방향
}

// ============================================================
// 페어별 주문 가능 정보 조회 (GET /orders/chance)
// ============================================================

// OrderChance 주문 가능 정보
type OrderChance struct {
	BidFee      string                 `json:"bid_fee"`       // 매수 시 적용되는 수수료율
	AskFee      string                 `json:"ask_fee"`       // 매도 시 적용되는 수수료율
	MakerBidFee string                 `json:"maker_bid_fee"` // 매수 maker 주문 수수료 비율
	MakerAskFee string                 `json:"maker_ask_fee"` // 매도 maker 주문 수수료 비율
	Market      map[string]interface{} `json:"market"`        // 마켓 정보
	BidAccount  map[string]interface{} `json:"bid_account"`   // 호가 자산(Quote Asset) 계좌 정보
	AskAccount  map[string]interface{} `json:"ask_account"`   // 기준 자산(Base Asset) 계좌 정보
}

// GetOrderChanceRequest 페어별 주문 가능 정보 조회 요청
type GetOrderChanceRequest struct {
	Market string `json:"market"` // 조회할 페어(거래쌍)
}

// GetOrderChance 페어별 주문 가능 정보 조회 (GET /v1/orders/chance)
func (c *Client) GetOrderChance(ctx context.Context, req *GetOrderChanceRequest) (*OrderChance, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.Market != "" {
		query["market"] = req.Market
	}

	var result OrderChance
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/orders/chance", query, &result)
	return &result, err
}

// ============================================================
// 개별 주문 조회 (GET /order)
// ============================================================

// GetOrderRequest 개별 주문 조회 요청
type GetOrderRequest struct {
	Uuid       string `json:"uuid"`       // 조회할 주문의 유일식별자(UUID)
	Identifier string `json:"identifier"` // 조회할 주문의 클라이언트 지정 식별자
}

// GetOrder 개별 주문 조회 (GET /v1/order)
func (c *Client) GetOrder(ctx context.Context, req *GetOrderRequest) (*Order, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.Uuid != "" {
		query["uuid"] = req.Uuid
	}
	if req.Identifier != "" {
		query["identifier"] = req.Identifier
	}

	var result Order
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/order", query, &result)
	return &result, err
}

// ============================================================
// id로 주문 목록 조회 (GET /orders/uuids)
// ============================================================

// ListOrdersByIdsRequest id로 주문 목록 조회 요청
type ListOrdersByIdsRequest struct {
	Market      string   `json:"market"`      // 조회할 페어(거래쌍)
	Uuids       []string `json:"uuids"`       // 조회할 주문의 UUID 목록
	Identifiers []string `json:"identifiers"` // 조회할 주문의 클라이언트 지정 식별자 목록
	OrderBy     string   `json:"order_by"`    // 결과 정렬 방식 (asc, desc)
}

// ListOrdersByIds id로 주문 목록 조회 (GET /v1/orders/uuids)
func (c *Client) ListOrdersByIds(ctx context.Context, req *ListOrdersByIdsRequest) ([]Order, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Market != "" {
		query["market"] = req.Market
	}
	if len(req.Uuids) > 0 {
		query["uuids[]"] = req.Uuids
	}
	if len(req.Identifiers) > 0 {
		query["identifiers[]"] = req.Identifiers
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}

	var result []Order
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/orders/uuids", query, &result)
	return result, err
}

// ============================================================
// 체결 대기 주문 목록 조회 (GET /orders/open)
// ============================================================

// ListOpenOrdersRequest 체결 대기 주문 목록 조회 요청
type ListOpenOrdersRequest struct {
	Market  string   `json:"market"`   // 조회할 페어(거래쌍)
	State   string   `json:"state"`    // 주문의 상태 (wait, watch)
	States  []string `json:"states"`   // 주문의 상태 배열
	Page    int      `json:"page"`     // 조회할 페이지 번호
	Limit   int      `json:"limit"`    // 요청 개수 (default: 100, max: 100)
	OrderBy string   `json:"order_by"` // 결과 정렬 방식 (asc, desc)
}

// ListOpenOrders 체결 대기 주문 목록 조회 (GET /v1/orders/open)
func (c *Client) ListOpenOrders(ctx context.Context, req *ListOpenOrdersRequest) ([]Order, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Market != "" {
		query["market"] = req.Market
	}
	if req.State != "" {
		query["state"] = req.State
	}
	if len(req.States) > 0 {
		query["states[]"] = req.States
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

	var result []Order
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/orders/open", query, &result)
	return result, err
}

// ============================================================
// 종료 주문 목록 조회 (GET /orders/closed)
// ============================================================

// ListClosedOrdersRequest 종료 주문 목록 조회 요청
type ListClosedOrdersRequest struct {
	Market    string   `json:"market"`     // 조회할 페어(거래쌍)
	State     string   `json:"state"`      // 주문의 상태 (done, cancel)
	States    []string `json:"states"`     // 주문의 상태 배열
	StartTime string   `json:"start_time"` // 조회 기간의 시작 시각
	EndTime   string   `json:"end_time"`   // 조회 기간의 종료 시각
	Limit     int      `json:"limit"`      // 요청 개수 (default: 100, max: 1000)
	OrderBy   string   `json:"order_by"`   // 결과 정렬 방식 (asc, desc)
}

// ListClosedOrders 종료 주문 목록 조회 (GET /v1/orders/closed)
func (c *Client) ListClosedOrders(ctx context.Context, req *ListClosedOrdersRequest) ([]Order, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if req.Market != "" {
		query["market"] = req.Market
	}
	if req.State != "" {
		query["state"] = req.State
	}
	if len(req.States) > 0 {
		query["states[]"] = req.States
	}
	if req.StartTime != "" {
		query["start_time"] = req.StartTime
	}
	if req.EndTime != "" {
		query["end_time"] = req.EndTime
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}

	var result []Order
	err := c.DoQuery(ctx, http.MethodGet, true, "/v1/orders/closed", query, &result)
	return result, err
}

// ============================================================
// 주문 생성 (POST /orders)
// ============================================================

// NewOrderRequest 주문 생성 요청
type NewOrderRequest struct {
	Market      string `json:"market"`        // 주문을 대상 페어(거래쌍)
	Side        string `json:"side"`          // 주문 방향 (bid: 매수, ask: 매도)
	Volume      string `json:"volume"`        // 주문 수량
	Price       string `json:"price"`         // 주문 단가 또는 총액
	OrdType     string `json:"ord_type"`      // 주문 유형 (limit, price, market, best)
	Identifier  string `json:"identifier"`    // 클라이언트 지정 주문 식별자
	TimeInForce string `json:"time_in_force"` // 주문 체결 조건 (fok, ioc, post_only)
	SmpType     string `json:"smp_type"`      // 자전거래 체결 방지 모드
}

// NewOrderResponse 주문 생성 응답
type NewOrderResponse struct {
	Market          string `json:"market"`           // 페어(거래쌍)의 코드
	Uuid            string `json:"uuid"`             // 주문의 유일 식별자
	Side            string `json:"side"`             // 주문 방향
	OrdType         string `json:"ord_type"`         // 주문 유형
	Price           string `json:"price"`            // 주문 단가 또는 총액
	State           string `json:"state"`            // 주문 상태
	CreatedAt       string `json:"created_at"`       // 주문 생성 시각
	Volume          string `json:"volume"`           // 주문 요청 수량
	RemainingVolume string `json:"remaining_volume"` // 체결 후 남은 주문 양
	ExecutedVolume  string `json:"executed_volume"`  // 체결된 양
	ReservedFee     string `json:"reserved_fee"`     // 수수료로 예약된 비용
	RemainingFee    string `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string `json:"paid_fee"`         // 사용된 수수료
	Locked          string `json:"locked"`           // 거래에 사용 중인 비용
	TradesCount     int    `json:"trades_count"`     // 주문에 대한 체결 건수
	TimeInForce     string `json:"time_in_force"`    // 주문 체결 옵션
	Identifier      string `json:"identifier"`       // 클라이언트 지정 주문 식별자
	SmpType         string `json:"smp_type"`         // 자전거래 체결 방지 모드
	PreventedVolume string `json:"prevented_volume"` // SMP로 취소된 수량
	PreventedLocked string `json:"prevented_locked"` // SMP로 해제된 자산
}

// NewOrder 주문 생성 (POST /v1/orders)
func (c *Client) NewOrder(ctx context.Context, req *NewOrderRequest) (*NewOrderResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.Market != "" {
		query["market"] = req.Market
	}
	if req.Side != "" {
		query["side"] = req.Side
	}
	if req.OrdType != "" {
		query["ord_type"] = req.OrdType
	}
	if req.Volume != "" {
		query["volume"] = req.Volume
	}
	if req.Price != "" {
		query["price"] = req.Price
	}
	if req.Identifier != "" {
		query["identifier"] = req.Identifier
	}
	if req.TimeInForce != "" {
		query["time_in_force"] = req.TimeInForce
	}
	if req.SmpType != "" {
		query["smp_type"] = req.SmpType
	}

	var result NewOrderResponse
	err := c.DoBody(ctx, http.MethodPost, true, "/v1/orders", query, &result)
	return &result, err
}

// ============================================================
// 주문 생성 테스트 (POST /orders/test)
// ============================================================

// TestOrderRequest 주문 생성 테스트 요청
type TestOrderRequest struct {
	Market      string `json:"market"`        // 주문을 대상 페어(거래쌍)
	Side        string `json:"side"`          // 주문 방향 (bid: 매수, ask: 매도)
	Volume      string `json:"volume"`        // 주문 수량
	Price       string `json:"price"`         // 주문 단가 또는 총액
	OrdType     string `json:"ord_type"`      // 주문 유형 (limit, price, market, best)
	Identifier  string `json:"identifier"`    // 클라이언트 지정 주문 식별자
	TimeInForce string `json:"time_in_force"` // 주문 체결 조건
	SmpType     string `json:"smp_type"`      // 자전거래 체결 방지 모드
}

// TestOrderResponse 주문 생성 테스트 응답
type TestOrderResponse struct {
	Market          string `json:"market"`           // 페어(거래쌍)의 코드
	Uuid            string `json:"uuid"`             // 주문의 유일 식별자 (테스트용)
	Side            string `json:"side"`             // 주문 방향
	OrdType         string `json:"ord_type"`         // 주문 유형
	Price           string `json:"price"`            // 주문 단가 또는 총액
	State           string `json:"state"`            // 주문 상태 (wait)
	CreatedAt       string `json:"created_at"`       // 주문 생성 시각
	Volume          string `json:"volume"`           // 주문 요청 수량
	RemainingVolume string `json:"remaining_volume"` // 체결 후 남은 주문 양
	ExecutedVolume  string `json:"executed_volume"`  // 체결된 양
	ReservedFee     string `json:"reserved_fee"`     // 수수료로 예약된 비용
	RemainingFee    string `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string `json:"paid_fee"`         // 사용된 수수료
	Locked          string `json:"locked"`           // 거래에 사용 중인 비용
	TradesCount     int    `json:"trades_count"`     // 주문에 대한 체결 건수
	TimeInForce     string `json:"time_in_force"`    // 주문 체결 옵션
	Identifier      string `json:"identifier"`       // 클라이언트 지정 주문 식별자
	SmpType         string `json:"smp_type"`         // 자전거래 체결 방지 모드
	PreventedVolume string `json:"prevented_volume"` // SMP로 취소된 수량
	PreventedLocked string `json:"prevented_locked"` // SMP로 해제된 자산
}

// TestOrder 주문 생성 테스트 (POST /v1/orders/test)
func (c *Client) TestOrder(ctx context.Context, req *TestOrderRequest) (*TestOrderResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.Market != "" {
		query["market"] = req.Market
	}
	if req.Side != "" {
		query["side"] = req.Side
	}
	if req.OrdType != "" {
		query["ord_type"] = req.OrdType
	}
	if req.Volume != "" {
		query["volume"] = req.Volume
	}
	if req.Price != "" {
		query["price"] = req.Price
	}
	if req.Identifier != "" {
		query["identifier"] = req.Identifier
	}
	if req.TimeInForce != "" {
		query["time_in_force"] = req.TimeInForce
	}
	if req.SmpType != "" {
		query["smp_type"] = req.SmpType
	}

	var result TestOrderResponse
	err := c.DoBody(ctx, http.MethodPost, true, "/v1/orders/test", query, &result)
	return &result, err
}

// ============================================================
// 개별 주문 취소 접수 (DELETE /order)
// ============================================================

// CancelOrderRequest 개별 주문 취소 요청
type CancelOrderRequest struct {
	Uuid       string `json:"uuid"`       // 취소할 주문의 유일식별자(UUID)
	Identifier string `json:"identifier"` // 취소할 주문의 클라이언트 지정 식별자
}

// CancelOrderResponse 개별 주문 취소 응답
type CancelOrderResponse struct {
	Market          string `json:"market"`           // 페어(거래쌍)의 코드
	Uuid            string `json:"uuid"`             // 주문의 유일 식별자
	Side            string `json:"side"`             // 주문 방향
	OrdType         string `json:"ord_type"`         // 주문 유형
	Price           string `json:"price"`            // 주문 단가 또는 총액
	State           string `json:"state"`            // 주문 상태
	CreatedAt       string `json:"created_at"`       // 주문 생성 시각
	Volume          string `json:"volume"`           // 주문 요청 수량
	RemainingVolume string `json:"remaining_volume"` // 체결 후 남은 주문 양
	ExecutedVolume  string `json:"executed_volume"`  // 체결된 양
	ReservedFee     string `json:"reserved_fee"`     // 수수료로 예약된 비용
	RemainingFee    string `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string `json:"paid_fee"`         // 사용된 수수료
	Locked          string `json:"locked"`           // 거래에 사용 중인 비용
	TimeInForce     string `json:"time_in_force"`    // 주문 체결 옵션
	Identifier      string `json:"identifier"`       // 클라이언트 지정 주문 식별자
	SmpType         string `json:"smp_type"`         // 자전거래 체결 방지 모드
	PreventedVolume string `json:"prevented_volume"` // SMP로 취소된 수량
	PreventedLocked string `json:"prevented_locked"` // SMP로 해제된 자산
	TradesCount     int    `json:"trades_count"`     // 주문에 대한 체결 건수
}

// CancelOrder 개별 주문 취소 접수 (DELETE /v1/order)
func (c *Client) CancelOrder(ctx context.Context, req *CancelOrderRequest) (*CancelOrderResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.Uuid != "" {
		query["uuid"] = req.Uuid
	}
	if req.Identifier != "" {
		query["identifier"] = req.Identifier
	}

	var result CancelOrderResponse
	err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/order", query, &result)
	return &result, err
}

// ============================================================
// id로 주문 목록 취소 접수 (DELETE /orders/uuids)
// ============================================================

// CancelOrdersByIdsRequest id로 주문 목록 취소 요청
type CancelOrdersByIdsRequest struct {
	Uuids       []string `json:"uuids"`       // 취소할 주문의 UUID 목록
	Identifiers []string `json:"identifiers"` // 취소할 주문의 클라이언트 지정 식별자 목록
}

// CancelOrdersByIdsResponse id로 주문 목록 취소 응답
type CancelOrdersByIdsResponse struct {
	Success map[string]interface{} `json:"success"` // 성공적으로 취소된 주문 정보
	Failed  map[string]interface{} `json:"failed"`  // 취소 실패한 주문 정보
}

// CancelOrdersByIds id로 주문 목록 취소 접수 (DELETE /v1/orders/uuids)
func (c *Client) CancelOrdersByIds(ctx context.Context, req *CancelOrdersByIdsRequest) (*CancelOrdersByIdsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := make(map[string]any)
	if len(req.Uuids) > 0 {
		query["uuids[]"] = req.Uuids
	}
	if len(req.Identifiers) > 0 {
		query["identifiers[]"] = req.Identifiers
	}

	var result CancelOrdersByIdsResponse
	err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/orders/uuids", query, &result)
	return &result, err
}

// ============================================================
// 주문 일괄 취소 접수 (DELETE /orders/open)
// ============================================================

// BatchCancelOrdersRequest 주문 일괄 취소 요청
type BatchCancelOrdersRequest struct {
	QuoteCurrencies string `json:"quote_currencies"` // 주문 취소 대상 마켓 목록
	CancelSide      string `json:"cancel_side"`      // 취소할 주문의 매수/매도 방향 구분
	Count           int    `json:"count"`            // 취소할 주문의 최대 개수
	OrderBy         string `json:"order_by"`         // 취소할 주문의 정렬 방식
	Pairs           string `json:"pairs"`            // 페어(거래쌍) 목록
	ExcludePairs    string `json:"exclude_pairs"`    // 제외할 페어(거래쌍) 목록
}

// BatchCancelOrdersResponse 주문 일괄 취소 응답
type BatchCancelOrdersResponse struct {
	Success map[string]interface{} `json:"success"` // 성공적으로 취소된 주문 정보
	Failed  map[string]interface{} `json:"failed"`  // 취소 실패한 주문 정보
}

// BatchCancelOrders 주문 일괄 취소 접수 (DELETE /v1/orders/open)
func (c *Client) BatchCancelOrders(ctx context.Context, req *BatchCancelOrdersRequest) (*BatchCancelOrdersResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.QuoteCurrencies != "" {
		query["quote_currencies"] = req.QuoteCurrencies
	}
	if req.CancelSide != "" {
		query["cancel_side"] = req.CancelSide
	}
	if req.Count > 0 {
		query["count"] = req.Count
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}
	if req.Pairs != "" {
		query["pairs"] = req.Pairs
	}
	if req.ExcludePairs != "" {
		query["exclude_pairs"] = req.ExcludePairs
	}

	var result BatchCancelOrdersResponse
	err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/orders/open", query, &result)
	return &result, err
}

// ============================================================
// 취소 후 재주문 (POST /orders/cancel_and_new)
// ============================================================

// CancelAndNewOrderRequest 취소 후 재주문 요청
type CancelAndNewOrderRequest struct {
	PrevOrderUuid       string `json:"prev_order_uuid"`       // 취소할 주문의 유일식별자(UUID)
	PrevOrderIdentifier string `json:"prev_order_identifier"` // 취소할 주문의 클라이언트 지정 식별자
	NewOrdType          string `json:"new_ord_type"`          // 신규 주문의 주문 유형
	NewVolume           string `json:"new_volume"`            // 신규 주문 수량
	NewPrice            string `json:"new_price"`             // 신규 주문 단가 또는 총액
	NewIdentifier       string `json:"new_identifier"`        // 신규 주문의 클라이언트 지정 식별자
	NewTimeInForce      string `json:"new_time_in_force"`     // 신규 주문의 주문 체결 조건
	NewSmpType          string `json:"new_smp_type"`          // 신규 주문의 SMP 모드
}

// CancelAndNewOrderResponse 취소 후 재주문 응답
type CancelAndNewOrderResponse struct {
	Market             string `json:"market"`               // 취소할 페어(거래쌍)의 코드
	Uuid               string `json:"uuid"`                 // 취소할 주문의 유일 식별자
	Identifier         string `json:"identifier"`           // 클라이언트 지정 주문 식별자
	Side               string `json:"side"`                 // 취소할 주문의 방향
	OrdType            string `json:"ord_type"`             // 취소할 주문의 유형
	Price              string `json:"price"`                // 취소할 주문의 단가 또는 총액
	State              string `json:"state"`                // 취소할 주문의 상태
	CreatedAt          string `json:"created_at"`           // 취소할 주문의 생성 시각
	Volume             string `json:"volume"`               // 취소할 주문의 수량
	RemainingVolume    string `json:"remaining_volume"`     // 취소할 주문의 남은 주문 양
	ExecutedVolume     string `json:"executed_volume"`      // 취소할 주문의 체결된 양
	ReservedFee        string `json:"reserved_fee"`         // 취소할 주문의 예약된 수수료
	RemainingFee       string `json:"remaining_fee"`        // 취소할 주문의 남은 수수료
	PaidFee            string `json:"paid_fee"`             // 취소할 주문의 사용된 수수료
	Locked             string `json:"locked"`               // 취소할 주문의 사용 중인 비용
	PreventedVolume    string `json:"prevented_volume"`     // SMP로 취소된 수량
	PreventedLocked    string `json:"prevented_locked"`     // SMP로 해제된 자산
	SmpType            string `json:"smp_type"`             // 자전거래 체결 방지 모드
	TradesCount        int    `json:"trades_count"`         // 취소할 주문에 대한 체결 건수
	TimeInForce        string `json:"time_in_force"`        // 주문 체결 옵션
	NewOrderUuid       string `json:"new_order_uuid"`       // 신규 생성된 주문의 유일 식별자
	NewOrderIdentifier string `json:"new_order_identifier"` // 신규 생성된 주문의 클라이언트 지정 식별자
}

// CancelAndNewOrder 취소 후 재주문 (POST /v1/orders/cancel_and_new)
func (c *Client) CancelAndNewOrder(ctx context.Context, req *CancelAndNewOrderRequest) (*CancelAndNewOrderResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("요청 파라미터는 필수입니다")
	}

	query := map[string]any{}
	if req.PrevOrderUuid != "" {
		query["prev_order_uuid"] = req.PrevOrderUuid
	}
	if req.PrevOrderIdentifier != "" {
		query["prev_order_identifier"] = req.PrevOrderIdentifier
	}
	if req.NewOrdType != "" {
		query["new_ord_type"] = req.NewOrdType
	}
	if req.NewVolume != "" {
		query["new_volume"] = req.NewVolume
	}
	if req.NewPrice != "" {
		query["new_price"] = req.NewPrice
	}
	if req.NewIdentifier != "" {
		query["new_identifier"] = req.NewIdentifier
	}
	if req.NewTimeInForce != "" {
		query["new_time_in_force"] = req.NewTimeInForce
	}
	if req.NewSmpType != "" {
		query["new_smp_type"] = req.NewSmpType
	}

	var result CancelAndNewOrderResponse
	err := c.DoBody(ctx, http.MethodPost, true, "/v1/orders/cancel_and_new", query, &result)
	return &result, err
}
