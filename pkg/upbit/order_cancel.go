package upbit

import (
	"context"
	"fmt"
	"net/http"
)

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

// BatchCancelOrdersRequest 주문 일괄 취소 요청
type BatchCancelOrdersRequest struct {
	QuoteCurrencies string `json:"quote_currencies"` // 주문 취소 대상 마켓 목록
	CancelSide      string `json:"cancel_side"`      // 취소할 주문의 매수/매도 방향 구분
	Count           int    `json:"count"`            // 취소할 주문의 최대 개수
	OrderBy         string `json:"order_by"`         // 취소할 주문의 정렬 방식
	Pairs           string `json:"pairs"`            // 페어(거래쌍) 목록
	ExcludePairs    string `json:"excluded_pairs"`   // 제외할 페어(거래쌍) 목록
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
		query["excluded_pairs"] = req.ExcludePairs
	}

	var result BatchCancelOrdersResponse
	err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/orders/open", query, &result)
	return &result, err
}
