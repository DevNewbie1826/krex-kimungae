package upbit

import (
	"context"
	"fmt"
	"net/http"
)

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
