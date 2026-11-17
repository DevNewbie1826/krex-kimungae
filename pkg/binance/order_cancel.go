package binance

import (
	"context"
	"net/http"
)

// CancelOrderRequest 는 주문 취소 요청입니다.
type CancelOrderRequest struct {
	Symbol             string `json:"symbol"`             // 심볼 (필수)
	OrderID            int64  `json:"orderId"`            // 취소할 주문 ID
	OrigClientOrderID  string `json:"origClientOrderId"`  // 취소할 주문의 클라이언트 ID (OrderID 와 택1)
	NewClientOrderID   string `json:"newClientOrderId"`   // 취소 요청의 클라이언트 ID
	CancelRestrictions string `json:"cancelRestrictions"` // ONLY_NEW | ONLY_PARTIALLY_FILLED
}

// CancelOrder 는 주문을 취소합니다. (DELETE /api/v3/order)
// 요청 가중치: 1. orderId 만 보내는 편이 가장 빠릅니다.
func (c *Client) CancelOrder(ctx context.Context, req *CancelOrderRequest) (*Order, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}
	if req.OrderID == 0 && req.OrigClientOrderID == "" {
		return nil, errMissingOneOf("orderId", "origClientOrderId")
	}

	query := map[string]any{"symbol": req.Symbol}
	if req.OrderID != 0 {
		query["orderId"] = req.OrderID
	}
	if req.OrigClientOrderID != "" {
		query["origClientOrderId"] = req.OrigClientOrderID
	}
	if req.NewClientOrderID != "" {
		query["newClientOrderId"] = req.NewClientOrderID
	}
	if req.CancelRestrictions != "" {
		query["cancelRestrictions"] = req.CancelRestrictions
	}

	var order Order
	if err := c.DoQuery(ctx, http.MethodDelete, true, "/api/v3/order", query, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// CancelOrdersByIdsRequest 는 심볼 단위 일괄 취소 요청입니다.
// Upbit 의 CancelOrdersByIds(여러 UUID 동시 취소)에 해당하는 Binance 방식은
// 심볼의 모든 미체결 주문을 취소하는 DELETE /api/v3/openOrders 입니다.
type CancelOrdersByIdsRequest struct {
	Symbol string `json:"symbol"` // 심볼 (필수)
}

// CancelOrdersByIds 는 심볼의 모든 미체결 주문을 취소합니다. (DELETE /api/v3/openOrders)
// 요청 가중치: 1.
func (c *Client) CancelOrdersByIds(ctx context.Context, req *CancelOrdersByIdsRequest) ([]Order, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	var orders []Order
	if err := c.DoQuery(ctx, http.MethodDelete, true, "/api/v3/openOrders", map[string]any{
		"symbol": req.Symbol,
	}, &orders); err != nil {
		return nil, err
	}

	return orders, nil
}
