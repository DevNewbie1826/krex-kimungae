package bithumb

import (
	"context"
	"net/http"
)

// TwapOrderRequest TWAP 주문 요청
type TwapOrderRequest struct {
	Market    string `json:"market"`    // Market ID
	Side      string `json:"side"`      // 주문 종류 (bid 매수, ask 매도)
	Volume    string `json:"volume"`    // 주문 수량 (매도시 필수)
	Price     string `json:"price"`     // 주문 가격 (매수시 필수)
	Duration  string `json:"duration"`  // 주문 시간 (twap 주문이 진행되는 시간) - 초
	Frequency string `json:"frequency"` // 주문 간격 - 초
}

// TwapOrderResponse TWAP 주문 응답
type TwapOrderResponse struct {
	AlgoOrderID string `json:"algo_order_id"` // TWAP 주문 ID
}

// TwapOrderRequest TWAP 주문 요청 (POST /v1/twap)
func (c *Client) TwapOrderRequest(ctx context.Context, req TwapOrderRequest) (*TwapOrderResponse, error) {
	params := map[string]any{
		"market":    req.Market,
		"side":      req.Side,
		"volume":    req.Volume,
		"price":     req.Price,
		"duration":  req.Duration,
		"frequency": req.Frequency,
	}

	var result TwapOrderResponse
	if err := c.DoBody(ctx, http.MethodPost, true, "/v1/twap", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// CancelTwapOrderRequest TWAP 주문 취소 요청
type CancelTwapOrderRequest struct {
	AlgoOrderID string `json:"algo_order_id"` // 취소할 TWAP 주문 ID
}

// CancelTwapOrderResponse TWAP 주문 취소 응답
type CancelTwapOrderResponse struct {
	AlgoOrderID string `json:"algo_order_id"` // 취소된 TWAP 주문 ID
}

// CancelTwapOrder TWAP 주문 취소 (DELETE /v1/twap)
func (c *Client) CancelTwapOrder(ctx context.Context, req CancelTwapOrderRequest) (*CancelTwapOrderResponse, error) {
	query := map[string]any{
		"algo_order_id": req.AlgoOrderID,
	}

	var result CancelTwapOrderResponse
	if err := c.DoQuery(ctx, http.MethodDelete, true, "/v1/twap", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// TwapOrderInfo TWAP 주문 정보
type TwapOrderInfo struct {
	UUID                string  `json:"uuid"`                  // TWAP 주문 ID
	Side                string  `json:"side"`                  // 주문 종류
	Price               string  `json:"price"`                 // 주문 당시 화폐 가격
	State               string  `json:"state"`                 // 주문 상태
	Market              string  `json:"market"`                // 마켓의 유일키
	CreatedAt           string  `json:"created_at"`            // 주문 생성 시간
	Volume              string  `json:"volume"`                // 사용자가 입력한 주문 양
	FinishedAt          string  `json:"finished_at"`           // 주문 종료 시간
	TotalOrderCount     float64 `json:"total_order_count"`     // 주문 전체 건수
	TotalTradesCount    float64 `json:"total_trades_count"`    // 주문에 걸린 전체 체결 수
	ProgressCount       float64 `json:"progress_count"`        // 주문 진행 건수
	TotalExecutedAmount string  `json:"total_executed_amount"` // 주문 총 체결 금액
	TotalExecutedVolume string  `json:"total_executed_volume"` // 주문 총 체결 수량
	AvgTradePrice       string  `json:"avg_trade_price"`       // 주문 평균 체결 단가
	CanceledAt          string  `json:"canceled_at"`           // 주문 취소 시간
	CancelType          string  `json:"cancel_type"`           // 주문 취소 타입
}

// ListTwapOrdersRequest TWAP 주문내역 조회 요청
type ListTwapOrdersRequest struct {
	Market  string   `json:"market"`   // 마켓 ID (Optional)
	UUIDs   []string `json:"uuids"`    // TWAP 주문 ID 목록 (Optional)
	State   string   `json:"state"`    // 주문 상태 (Optional)
	NextKey string   `json:"next_key"` // 다음 페이지 조회를 위한 커서 값 (Optional)
	Limit   int      `json:"limit"`    // 개수 제한 (Optional)
	OrderBy string   `json:"order_by"` // 정렬방식 (asc, desc) (Optional)
}

// ListTwapOrdersResponse TWAP 주문내역 조회 응답
type ListTwapOrdersResponse struct {
	HasNext bool            `json:"has_next"` // 다음 페이지 존재 여부
	NextKey string          `json:"next_key"` // 다음 페이지 조회를 위한 커서 값
	Data    []TwapOrderInfo `json:"data"`     // TWAP 주문 목록
}

// ListTwapOrders TWAP 주문내역 조회 (GET /v1/twap)
func (c *Client) ListTwapOrders(ctx context.Context, req ListTwapOrdersRequest) (*ListTwapOrdersResponse, error) {
	query := make(map[string]any)
	if req.Market != "" {
		query["market"] = req.Market
	}
	if len(req.UUIDs) > 0 {
		query["uuids[]"] = req.UUIDs
	}
	if req.State != "" {
		query["state"] = req.State
	}
	if req.NextKey != "" {
		query["next_key"] = req.NextKey
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}
	if req.OrderBy != "" {
		query["order_by"] = req.OrderBy
	}

	var result ListTwapOrdersResponse
	if err := c.DoQuery(ctx, http.MethodGet, true, "/v1/twap", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}
