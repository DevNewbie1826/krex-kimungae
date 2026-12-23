package binance

import (
	"context"
	"fmt"
	"net/http"
)

// 주문 방향
const (
	SideBuy  = "BUY"  // 매수
	SideSell = "SELL" // 매도
)

// 주문 유형
const (
	OrderTypeLimit           = "LIMIT"             // 지정가
	OrderTypeMarket          = "MARKET"            // 시장가
	OrderTypeLimitMaker      = "LIMIT_MAKER"       // 지정가 + 즉시체결 거부(post-only)
	OrderTypeStopLoss        = "STOP_LOSS"         // 손절 시장가
	OrderTypeStopLossLimit   = "STOP_LOSS_LIMIT"   // 손절 지정가
	OrderTypeTakeProfit      = "TAKE_PROFIT"       // 이익실현 시장가
	OrderTypeTakeProfitLimit = "TAKE_PROFIT_LIMIT" // 이익실현 지정가
)

// 주문 체결 조건
const (
	TimeInForceGTC = "GTC" // 취소될 때까지 유지
	TimeInForceIOC = "IOC" // 즉시 체결, 미체결분 취소
	TimeInForceFOK = "FOK" // 전량 체결 아니면 취소
)

// 주문 상태
const (
	OrderStatusNew             = "NEW"              // 체결 대기
	OrderStatusPartiallyFilled = "PARTIALLY_FILLED" // 부분 체결
	OrderStatusFilled          = "FILLED"           // 전량 체결
	OrderStatusCanceled        = "CANCELED"         // 취소됨
	OrderStatusPendingCancel   = "PENDING_CANCEL"   // 취소 처리 중
	OrderStatusRejected        = "REJECTED"         // 거부됨
	OrderStatusExpired         = "EXPIRED"          // 만료됨
	OrderStatusExpiredInMatch  = "EXPIRED_IN_MATCH" // 자기거래 방지로 만료
)

// NewOrderRequest 는 주문 생성 요청입니다.
// Upbit 의 NewOrderRequest 와 같은 역할이며, ord_type 대신 type/timeInForce 를 사용합니다.
type NewOrderRequest struct {
	Symbol                  string `json:"symbol"`                  // 심볼 (필수)
	Side                    string `json:"side"`                    // 주문 방향 (필수, Side*)
	Type                    string `json:"type"`                    // 주문 유형 (필수, OrderType*)
	TimeInForce             string `json:"timeInForce"`             // 체결 조건 (LIMIT 계열 필수, TimeInForce*)
	Quantity                string `json:"quantity"`                // 주문 수량
	QuoteOrderQty           string `json:"quoteOrderQty"`           // 시장가 매수/매도 금액 (quantity 대체)
	Price                   string `json:"price"`                   // 주문 단가
	NewClientOrderID        string `json:"newClientOrderId"`        // 클라이언트 지정 주문 ID (Upbit identifier 대응)
	StopPrice               string `json:"stopPrice"`               // 트리거 가격 (STOP/TAKE_PROFIT 계열)
	IcebergQty              string `json:"icebergQty"`              // 아이스버그 수량
	NewOrderRespType        string `json:"newOrderRespType"`        // 응답 유형 (ACK, RESULT, FULL)
	SelfTradePreventionMode string `json:"selfTradePreventionMode"` // 자기거래 방지 모드
}

// Fill 은 주문 체결 상세입니다.
type Fill struct {
	Price           string `json:"price"`           // 체결 가격
	Qty             string `json:"qty"`             // 체결 수량
	Commission      string `json:"commission"`      // 수수료
	CommissionAsset string `json:"commissionAsset"` // 수수료 자산
	TradeID         int64  `json:"tradeId"`         // 체결 ID
}

// NewOrderResponse 는 주문 생성 응답입니다. (ACK/RESULT/FULL 공통 상위 필드)
type NewOrderResponse struct {
	Symbol                  string           `json:"symbol"`                  // 심볼
	OrderID                 int64            `json:"orderId"`                 // 주문 ID
	OrderListID             int64            `json:"orderListId"`             // 주문 목록 ID (단일 주문은 -1)
	ClientOrderID           string           `json:"clientOrderId"`           // 클라이언트 주문 ID
	TransactTime            int64            `json:"transactTime"`            // 주문 접수 시각 (ms)
	Price                   string           `json:"price"`                   // 주문 단가
	OrigQty                 string           `json:"origQty"`                 // 주문 수량
	ExecutedQty             string           `json:"executedQty"`             // 체결 수량
	OrigQuoteOrderQty       string           `json:"origQuoteOrderQty"`       // 주문 금액
	CummulativeQuoteQty     string           `json:"cummulativeQuoteQty"`     // 누적 체결 금액
	Status                  string           `json:"status"`                  // 주문 상태
	TimeInForce             string           `json:"timeInForce"`             // 체결 조건
	Type                    string           `json:"type"`                    // 주문 유형
	Side                    string           `json:"side"`                    // 주문 방향
	WorkingTime             int64            `json:"workingTime"`             // 주문이 활성화된 시각 (ms)
	SelfTradePreventionMode string           `json:"selfTradePreventionMode"` // 자기거래 방지 모드
	Fills                   []Fill           `json:"fills"`                   // 체결 상세 (FULL 응답)
	PreventedMatches        []PreventedMatch `json:"preventedMatches"`        // STP 로 방지된 매칭 상세 (FULL 응답)
}

// NewOrder 는 주문을 생성합니다. (POST /api/v3/order)
// 요청 가중치: 1. 주문과 출금은 자동 재시도하지 않습니다.
// 2xx 응답에서 난 파싱 오류는 거절이 아니라 '모름'입니다. 주문이나 출금을 다시 넣기 전에 조회로 확인해 주세요.
func (c *Client) NewOrder(ctx context.Context, req *NewOrderRequest) (*NewOrderResponse, error) {
	if err := validateNewOrder(req); err != nil {
		return nil, err
	}

	var result NewOrderResponse
	if err := c.DoQuery(ctx, http.MethodPost, true, "/api/v3/order", newOrderQuery(req), &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// TestOrder 는 주문을 실제 전송하지 않고 서명/필터 검증만 수행합니다. (POST /api/v3/order/test)
// 요청 가중치: 1.
func (c *Client) TestOrder(ctx context.Context, req *NewOrderRequest) (*NewOrderResponse, error) {
	if err := validateNewOrder(req); err != nil {
		return nil, err
	}

	var result NewOrderResponse
	if err := c.DoQuery(ctx, http.MethodPost, true, "/api/v3/order/test", newOrderQuery(req), &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func validateNewOrder(req *NewOrderRequest) error {
	if req == nil {
		return errMissing("요청 파라미터")
	}
	if req.Symbol == "" {
		return errMissing("symbol")
	}
	if req.Side == "" {
		return errMissing("side")
	}
	if req.Type == "" {
		return errMissing("type")
	}
	if err := validateOrderTypeFields(orderTypeFieldsOf(req)); err != nil {
		return err
	}
	return nil
}

// orderTypeFields 는 주문 유형별 필수 파라미터 검사에 필요한 필드만 모은 뷰입니다.
// NewOrderRequest 와 CancelReplaceRequest 가 같은 필드를 같은 의미로 가지므로,
// 두 경로가 하나의 규칙(validateOrderTypeFields)을 공유합니다.
type orderTypeFields struct {
	Type          string
	TimeInForce   string
	Quantity      string
	QuoteOrderQty string
	Price         string
	StopPrice     string
	IcebergQty    string
}

func orderTypeFieldsOf(req *NewOrderRequest) orderTypeFields {
	return orderTypeFields{
		Type:          req.Type,
		TimeInForce:   req.TimeInForce,
		Quantity:      req.Quantity,
		QuoteOrderQty: req.QuoteOrderQty,
		Price:         req.Price,
		StopPrice:     req.StopPrice,
		IcebergQty:    req.IcebergQty,
	}
}

func orderTypeFieldsOfCancelReplace(req *CancelReplaceRequest) orderTypeFields {
	return orderTypeFields{
		Type:          req.Type,
		TimeInForce:   req.TimeInForce,
		Quantity:      req.Quantity,
		QuoteOrderQty: req.QuoteOrderQty,
		Price:         req.Price,
		StopPrice:     req.StopPrice,
		IcebergQty:    req.IcebergQty,
	}
}

// validateOrderTypeFields 는 주문 유형별 필수 파라미터를 검사합니다.
// (rest-api.md:2185-2192 의 표) 서버도 같은 규칙으로 거부하지만, 미리 알려주면
// 호출 측이 어떤 필드가 빠졌는지 바로 알 수 있습니다.
func validateOrderTypeFields(req orderTypeFields) error {
	switch req.Type {
	case OrderTypeLimit, OrderTypeStopLossLimit, OrderTypeTakeProfitLimit:
		if req.TimeInForce == "" {
			return fmt.Errorf("%s 주문에는 timeInForce 가 필요합니다", req.Type)
		}
		if err := requireQuantityAndPrice(req); err != nil {
			return err
		}
	case OrderTypeLimitMaker:
		if err := requireQuantityAndPrice(req); err != nil {
			return err
		}
	case OrderTypeMarket:
		if req.Quantity == "" && req.QuoteOrderQty == "" {
			return errMissingOneOf("quantity", "quoteOrderQty")
		}
	case OrderTypeStopLoss, OrderTypeTakeProfit:
		if req.Quantity == "" {
			return errMissing("quantity")
		}
	}

	// STOP/TAKE_PROFIT 계열은 트리거 가격이 있어야 주문이 성립합니다.
	// (rest-api.md:2189-2192: `stopPrice` 또는 `trailingDelta` 가 필수)
	// 이 클라이언트는 trailingDelta 를 모델링하지 않으므로 stopPrice 가 유일한 트리거입니다.
	switch req.Type {
	case OrderTypeStopLoss, OrderTypeStopLossLimit, OrderTypeTakeProfit, OrderTypeTakeProfitLimit:
		if req.StopPrice == "" {
			return errMissing("stopPrice")
		}
	}

	// 문서: icebergQty 를 쓰는 주문은 timeInForce 가 GTC 여야 합니다. (rest-api.md:2207)
	if req.IcebergQty != "" && req.TimeInForce != TimeInForceGTC {
		return fmt.Errorf("icebergQty 를 사용하려면 timeInForce 가 GTC 여야 합니다 (현재 %q)", req.TimeInForce)
	}

	return nil
}

// requireQuantityAndPrice 는 quantity 와 price 가 모두 있는지 확인합니다.
func requireQuantityAndPrice(req orderTypeFields) error {
	if req.Quantity == "" {
		return errMissing("quantity")
	}
	if req.Price == "" {
		return errMissing("price")
	}

	return nil
}

func newOrderQuery(req *NewOrderRequest) map[string]any {
	query := map[string]any{
		"symbol": req.Symbol,
		"side":   req.Side,
		"type":   req.Type,
	}

	if req.TimeInForce != "" {
		query["timeInForce"] = req.TimeInForce
	}
	if req.Quantity != "" {
		query["quantity"] = req.Quantity
	}
	if req.QuoteOrderQty != "" {
		query["quoteOrderQty"] = req.QuoteOrderQty
	}
	if req.Price != "" {
		query["price"] = req.Price
	}
	if req.NewClientOrderID != "" {
		query["newClientOrderId"] = req.NewClientOrderID
	}
	if req.StopPrice != "" {
		query["stopPrice"] = req.StopPrice
	}
	if req.IcebergQty != "" {
		query["icebergQty"] = req.IcebergQty
	}
	if req.NewOrderRespType != "" {
		query["newOrderRespType"] = req.NewOrderRespType
	}
	if req.SelfTradePreventionMode != "" {
		query["selfTradePreventionMode"] = req.SelfTradePreventionMode
	}

	return query
}

// CancelReplaceRequest 는 주문 취소 후 재주문 요청입니다.
// Upbit 의 CancelAndNewOrderRequest 에 대응합니다.
type CancelReplaceRequest struct {
	Symbol                  string `json:"symbol"`                  // 심볼 (필수)
	Side                    string `json:"side"`                    // 신규 주문 방향 (필수)
	Type                    string `json:"type"`                    // 신규 주문 유형 (필수)
	CancelReplaceMode       string `json:"cancelReplaceMode"`       // STOP_ON_FAILURE | ALLOW_FAILURE (필수)
	CancelOrderID           int64  `json:"cancelOrderId"`           // 취소할 주문 ID
	CancelOrigClientOrderID string `json:"cancelOrigClientOrderId"` // 취소할 주문의 클라이언트 ID
	CancelNewClientOrderID  string `json:"cancelNewClientOrderId"`  // 취소 요청의 클라이언트 ID
	CancelRestrictions      string `json:"cancelRestrictions"`      // ONLY_NEW | ONLY_PARTIALLY_FILLED
	TimeInForce             string `json:"timeInForce"`             // 신규 주문 체결 조건
	Quantity                string `json:"quantity"`                // 신규 주문 수량
	QuoteOrderQty           string `json:"quoteOrderQty"`           // 신규 주문 금액
	Price                   string `json:"price"`                   // 신규 주문 단가
	NewClientOrderID        string `json:"newClientOrderId"`        // 신규 주문 클라이언트 ID
	StopPrice               string `json:"stopPrice"`               // 트리거 가격
	IcebergQty              string `json:"icebergQty"`              // 아이스버그 수량
	NewOrderRespType        string `json:"newOrderRespType"`        // 신규 주문 응답 유형
	SelfTradePreventionMode string `json:"selfTradePreventionMode"` // 자기거래 방지 모드
}

// CancelReplaceResponse 는 취소 후 재주문 응답입니다.
// 부분 실패는 CancelReplaceError 로 반환됩니다.
type CancelReplaceResponse struct {
	CancelResult     string            `json:"cancelResult"`     // SUCCESS | FAILURE
	NewOrderResult   string            `json:"newOrderResult"`   // SUCCESS | FAILURE | NOT_ATTEMPTED
	CancelResponse   *Order            `json:"cancelResponse"`   // 취소된 주문 정보
	NewOrderResponse *NewOrderResponse `json:"newOrderResponse"` // 신규 주문 정보
}

// CancelAndNewOrder 는 주문을 취소하고 같은 심볼에 새 주문을 넣습니다. (POST /api/v3/order/cancelReplace)
// Upbit 의 CancelAndNewOrder 에 대응합니다. 요청 가중치: 1.
func (c *Client) CancelAndNewOrder(ctx context.Context, req *CancelReplaceRequest) (*CancelReplaceResponse, error) {
	if err := validateCancelReplace(req); err != nil {
		return nil, err
	}

	var result CancelReplaceResponse
	if err := c.DoQuery(ctx, http.MethodPost, true, "/api/v3/order/cancelReplace", cancelReplaceQuery(req), &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func validateCancelReplace(req *CancelReplaceRequest) error {
	if req == nil {
		return errMissing("요청 파라미터")
	}
	if req.Symbol == "" {
		return errMissing("symbol")
	}
	if req.Side == "" {
		return errMissing("side")
	}
	if req.Type == "" {
		return errMissing("type")
	}
	if req.CancelReplaceMode == "" {
		return errMissing("cancelReplaceMode")
	}
	if req.CancelOrderID == 0 && req.CancelOrigClientOrderID == "" {
		return errMissingOneOf("cancelOrderId", "cancelOrigClientOrderId")
	}
	// 새 주문도 /api/v3/order 와 같은 유형별 필수 파라미터 규칙을 따릅니다.
	if err := validateOrderTypeFields(orderTypeFieldsOfCancelReplace(req)); err != nil {
		return err
	}
	return nil
}

func cancelReplaceQuery(req *CancelReplaceRequest) map[string]any {
	query := map[string]any{
		"symbol":            req.Symbol,
		"side":              req.Side,
		"type":              req.Type,
		"cancelReplaceMode": req.CancelReplaceMode,
	}

	if req.CancelOrderID != 0 {
		query["cancelOrderId"] = req.CancelOrderID
	}
	if req.CancelOrigClientOrderID != "" {
		query["cancelOrigClientOrderId"] = req.CancelOrigClientOrderID
	}
	if req.CancelNewClientOrderID != "" {
		query["cancelNewClientOrderId"] = req.CancelNewClientOrderID
	}
	if req.CancelRestrictions != "" {
		query["cancelRestrictions"] = req.CancelRestrictions
	}
	if req.TimeInForce != "" {
		query["timeInForce"] = req.TimeInForce
	}
	if req.Quantity != "" {
		query["quantity"] = req.Quantity
	}
	if req.QuoteOrderQty != "" {
		query["quoteOrderQty"] = req.QuoteOrderQty
	}
	if req.Price != "" {
		query["price"] = req.Price
	}
	if req.NewClientOrderID != "" {
		query["newClientOrderId"] = req.NewClientOrderID
	}
	if req.StopPrice != "" {
		query["stopPrice"] = req.StopPrice
	}
	if req.IcebergQty != "" {
		query["icebergQty"] = req.IcebergQty
	}
	if req.NewOrderRespType != "" {
		query["newOrderRespType"] = req.NewOrderRespType
	}
	if req.SelfTradePreventionMode != "" {
		query["selfTradePreventionMode"] = req.SelfTradePreventionMode
	}

	return query
}
