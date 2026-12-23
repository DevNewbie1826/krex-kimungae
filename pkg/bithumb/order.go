package bithumb

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// 주문 상태 상수
const (
	OrderStateWait   = "wait"   // 체결 대기
	OrderStateDone   = "done"   // 전체 체결 완료
	OrderStateCancel = "cancel" // 취소
)

// 정렬 방식 상수
const (
	OrderByAsc  = "asc"  // 오름차순
	OrderByDesc = "desc" // 내림차순
)

// 주문 종류 상수
const (
	SideBid = "bid" // 매수
	SideAsk = "ask" // 매도
)

// 주문 방식 상수
const (
	OrderTypeLimit  = "limit"  // 지정가 주문
	OrderTypePrice  = "price"  // 시장가 주문(매수)
	OrderTypeMarket = "market" // 시장가 주문(매도)
)

// AvailableOrderInformationResponse 주문 가능 정보 응답
type AvailableOrderInformationResponse struct {
	BidFee      string                 `json:"bid_fee"`       // 매수 수수료
	AskFee      string                 `json:"ask_fee"`       // 매도 수수료
	MakerBidFee string                 `json:"maker_bid_fee"` // 메이커 매수 수수료
	MakerAskFee string                 `json:"maker_ask_fee"` // 메이커 매도 수수료
	Market      map[string]interface{} `json:"market"`        // 마켓 정보
	BidAccount  map[string]interface{} `json:"bid_account"`   // 매수 계좌 정보
	AskAccount  map[string]interface{} `json:"ask_account"`   // 매도 계좌 정보
}

// AvailableOrderInformation 주문 가능 정보 조회 (GET /v2/orders/chance)
func (c *Client) AvailableOrderInformation(ctx context.Context, market string) (AvailableOrderInformationResponse, error) {
	query := map[string]any{
		"market": market,
	}

	var result AvailableOrderInformationResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v2/orders/chance", query, &result)
	if err != nil {
		return AvailableOrderInformationResponse{}, fmt.Errorf("failed to get available order information: %w", err)
	}
	return result, nil
}

// Trade 체결 내역
type Trade struct {
	Market    string `json:"market"`     // 마켓 ID
	Uuid      string `json:"uuid"`       // 체결 UUID
	Price     string `json:"price"`      // 체결 가격
	Volume    string `json:"volume"`     // 체결 수량
	Funds     string `json:"funds"`      // 체결 금액
	Side      string `json:"side"`       // 매수/매도
	CreatedAt string `json:"created_at"` // 체결 시간
}

// GetIndividualOrderResponse 개별 주문 조회 응답
type GetIndividualOrderResponse struct {
	Uuid            string  `json:"uuid"`             // 주문의 고유 아이디
	Side            string  `json:"side"`             // 주문 종류 (bid: 매수, ask: 매도)
	OrdType         string  `json:"ord_type"`         // 주문 방식 (지정가, 시장가 등)
	Price           string  `json:"price"`            // 주문 가격
	State           string  `json:"state"`            // 주문 상태
	Market          string  `json:"market"`           // 마켓 ID
	CreatedAt       string  `json:"created_at"`       // 주문 생성 시간
	Volume          string  `json:"volume"`           // 주문 수량
	RemainingVolume string  `json:"remaining_volume"` // 미체결 수량
	ReservedFee     string  `json:"reserved_fee"`     // 예약 수수료
	RemainingFee    string  `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string  `json:"paid_fee"`         // 지급된 수수료
	Locked          string  `json:"locked"`           // 거래에 사용 중인 비용
	ExecutedVolume  string  `json:"executed_volume"`  // 체결된 수량
	TradesCount     int     `json:"trades_count"`     // 체결 건수
	Trades          []Trade `json:"trades"`           // 체결 내역
}

// GetIndividualOrder 개별 주문 조회 (GET /v2/order)
func (c *Client) GetIndividualOrder(ctx context.Context, uuid string) (GetIndividualOrderResponse, error) {
	query := map[string]any{
		"uuid": uuid,
	}

	var result GetIndividualOrderResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v2/order", query, &result)
	if err != nil {
		return GetIndividualOrderResponse{}, fmt.Errorf("failed to get individual order: %w", err)
	}
	return result, nil
}

// Order 주문 정보
type Order struct {
	Uuid            string `json:"uuid"`             // 주문의 고유 아이디
	Side            string `json:"side"`             // 주문 종류 (bid: 매수, ask: 매도)
	OrdType         string `json:"ord_type"`         // 주문 방식
	Price           string `json:"price"`            // 주문 가격
	State           string `json:"state"`            // 주문 상태
	Market          string `json:"market"`           // 마켓 ID
	CreatedAt       string `json:"created_at"`       // 주문 생성 시간
	Volume          string `json:"volume"`           // 주문 수량
	RemainingVolume string `json:"remaining_volume"` // 미체결 수량
	ReservedFee     string `json:"reserved_fee"`     // 예약 수수료
	RemainingFee    string `json:"remaining_fee"`    // 남은 수수료
	PaidFee         string `json:"paid_fee"`         // 지급된 수수료
	Locked          string `json:"locked"`           // 거래에 사용 중인 비용
	ExecutedVolume  string `json:"executed_volume"`  // 체결된 수량
	TradesCount     int    `json:"trades_count"`     // 체결 건수
}

// ListOrdersRequest 주문 리스트 조회 요청
type ListOrdersRequest struct {
	Market  string   // Market ID (예: KRW-BTC)
	State   string   // 주문 상태
	States  []string // 주문 상태 목록
	Uuids   []string // 주문 UUID의 목록
	Page    int      // 페이지 수
	Limit   int      // 개수 제한
	OrderBy string   // 정렬방식
}

// ListOrdersResponse 주문 리스트 조회 응답
type ListOrdersResponse []Order

// ListOrders 주문 리스트 조회 (GET /v2/orders)
func (c *Client) ListOrders(ctx context.Context, req ListOrdersRequest) (ListOrdersResponse, error) {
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
	if len(req.Uuids) > 0 {
		query["uuids[]"] = req.Uuids
	}
	if req.Page > 0 {
		query["page"] = strconv.Itoa(req.Page)
	}
	if req.Limit > 0 {
		query["limit"] = strconv.Itoa(req.Limit)
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}

	var result ListOrdersResponse
	err := c.DoQuery(ctx, http.MethodGet, true, "/v2/orders", query, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to list orders: %w", err)
	}
	return result, nil
}

// PlaceOrderRequest 주문하기 요청
type PlaceOrderRequest struct {
	Market    string `json:"market"`     // Market ID (ex: KRW-BTC)
	Side      string `json:"side"`       // 주문 종류 (bid: 매수, ask: 매도)
	Price     string `json:"price"`      // 유닛당 주문 가격 (지정가, 시장가 매수 시 필수)
	Volume    string `json:"volume"`     // 주문 수량 (지정가, 시장가 매도 시 필수)
	OrderType string `json:"order_type"` // 주문 방식 (limit: 지정가, price: 시장가 매수, market: 시장가 매도)
}

// PlaceOrderResponse 주문하기 응답
type PlaceOrderResponse struct {
	OrderId   string `json:"order_id"`   // 주문의 고유 아이디
	Market    string `json:"market"`     // 마켓의 유일키
	Side      string `json:"side"`       // 주문 종류
	OrderType string `json:"order_type"` // 주문 방식
	CreatedAt string `json:"created_at"` // 주문 생성 시간
}

// PlaceOrder 주문하기 (POST /v2/orders)
func (c *Client) PlaceOrder(ctx context.Context, req PlaceOrderRequest) (PlaceOrderResponse, error) {
	params := map[string]any{
		"market":     req.Market,
		"side":       req.Side,
		"order_type": req.OrderType,
	}
	if req.Price != "" {
		params["price"] = req.Price
	}
	if req.Volume != "" {
		params["volume"] = req.Volume
	}

	var result PlaceOrderResponse
	err := c.DoBody(ctx, http.MethodPost, true, "/v2/orders", params, &result)
	if err != nil {
		return PlaceOrderResponse{}, fmt.Errorf("failed to place order: %w", err)
	}
	return result, nil
}

// CancelOrderResponse 주문 취소 접수 응답
type CancelOrderResponse struct {
	OrderId   string `json:"order_id"`   // 주문의 고유 아이디
	CreatedAt string `json:"created_at"` // 주문 생성 시간
}

// CancelOrderRequest 주문 취소 접수 (DELETE /v2/order)
func (c *Client) CancelOrderRequest(ctx context.Context, orderID string) (CancelOrderResponse, error) {
	query := map[string]any{
		"order_id": orderID,
	}

	var result CancelOrderResponse
	err := c.DoQuery(ctx, http.MethodDelete, true, "/v2/order", query, &result)
	if err != nil {
		return CancelOrderResponse{}, fmt.Errorf("failed to cancel order: %w", err)
	}
	return result, nil
}
