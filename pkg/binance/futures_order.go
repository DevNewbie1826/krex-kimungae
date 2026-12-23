package binance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// 선물 주문 방향 (fapi side)
const (
	FuturesSideBuy  = "BUY"  // 매수 (숏 청산 방향)
	FuturesSideSell = "SELL" // 매도 (숏 진입 방향)
)

// 선물 주문 유형 (fapi type). 스팟과 값이 겹치지만 클라이언트가 달라 상수를 따로 둡니다.
const (
	FuturesOrderTypeLimit  = "LIMIT"
	FuturesOrderTypeMarket = "MARKET"
)

// 선물 포지션 방향. 헤지 모드에서만 의미가 있고 원웨이 모드에서는 BOTH 입니다.
const (
	PositionSideBoth  = "BOTH"
	PositionSideLong  = "LONG"
	PositionSideShort = "SHORT"
)

// 선물 주문 응답 유형. RESULT 로 보내면 MARKET 주문은 최종 FILLED 결과가 바로 옵니다.
const (
	FuturesRespTypeACK    = "ACK"
	FuturesRespTypeRESULT = "RESULT"
)

// FuturesNewOrderRequest 는 USDⓈ-M 선물 주문 생성 요청입니다. (POST /fapi/v1/order)
//
// 헤지 모드와 원웨이 모드의 차이가 큽니다.
//   - 원웨이(기본): positionSide 를 보내지 않고, 숏 포지션은 side=SELL + reduceOnly=false 로 엽니다.
//   - 헤지: positionSide=SHORT 를 반드시 보내고, reduceOnly 는 보낼 수 없습니다.
//
// ReduceOnly 와 PositionSide 를 동시에 지정하면 서버가 -1106 으로 거부하므로
// 요청 전에 검증합니다.
type FuturesNewOrderRequest struct {
	Symbol           string // 심볼 (예: BTCUSDT)
	Side             string // BUY | SELL
	PositionSide     string // BOTH | LONG | SHORT (헤지 모드에서 필수)
	Type             string // LIMIT | MARKET
	TimeInForce      string // LIMIT 일 때 필수 (GTC | IOC | FOK | GTX | GTD | RPI)
	Quantity         string // 수량 (stepSize 배수)
	Price            string // LIMIT 일 때 필수
	ReduceOnly       string // "true" | "false" — 헤지 모드에서는 보낼 수 없음
	NewClientOrderID string // ^[\.A-Z\:/a-z0-9_-]{1,36}$
	NewOrderRespType string // ACK | RESULT
	WorkingType      string // CONTRACT_PRICE | MARK_PRICE
}

// FuturesOrder 는 선물 주문 상태입니다. (POST/GET /fapi/v1/order)
//
// AvgPrice 와 CumQuote 는 시장가 체결의 실제 평균 단가를 알려주므로,
// "체결됐다"의 판정은 Status == FILLED 와 ExecutedQty 로 하고,
// 실제 체결 단가는 AvgPrice 로 기록합니다. 시장가 FILLED 주문의 후속
// 재조회가 실패하거나 빈 avgPrice 를 받으면 AvgPriceLookupError 에 원인이
// 담기며, 주문 결과 자체는 유효합니다.
type FuturesOrder struct {
	OrderID       int64  `json:"orderId"`
	ClientOrderID string `json:"clientOrderId"`
	Symbol        string `json:"symbol"`
	Side          string `json:"side"`
	PositionSide  string `json:"positionSide"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	Price         string `json:"price"`
	AvgPrice      string `json:"avgPrice"`
	OrigQty       string `json:"origQty"`
	ExecutedQty   string `json:"executedQty"`
	CumQuote      string `json:"cumQuote"`
	ReduceOnly    bool   `json:"reduceOnly"`
	TimeInForce   string `json:"timeInForce"`
	WorkingType   string `json:"workingType"`
	UpdateTime    int64  `json:"updateTime"`

	// AvgPriceLookupError 는 시장가 FILLED 주문의 체결 평균 단가를 주문 직후
	// 한 번 재조회했을 때, 그 조회가 실패했거나 응답의 avgPrice 가 비어 있었던
	// 원인을 담습니다. 재조회가 필요 없었거나 성공하면 nil 입니다.
	// 주문 자체는 이미 접수·체결된 것이므로 NewOrder 는 이 값을 error 로
	// 반환하지 않습니다. nil이 아니어도 주문은 접수된 것입니다. 다시 주문하지 말고 GetOrder로 체결가를 확인하세요
	AvgPriceLookupError error `json:"-"`
}

// IsFilled 는 주문이 전량 체결됐는지 확인합니다.
func (o FuturesOrder) IsFilled() bool { return o.Status == OrderStatusFilled }

// NewOrder 는 선물 주문을 생성합니다. (POST /fapi/v1/order, 서명 필요)
//
// fapi 는 스팟과 달리 파라미터를 **쿼리 문자열**로 받습니다(본문 아님).
// 서명도 그 쿼리 문자열을 대상으로 하므로 DoQuery 경로를 씁니다.
//
// 시장가 주문의 즉시 응답은 avgPrice/cumQuote 를 비워서 돌려줄 수 있습니다.
// 주문 ID 가 있고 Status 가 FILLED 이며 AvgPrice 가 비어 있으면 호출자의 ctx 로
// GET /fapi/v1/order 를 한 번 재조회해 실제 평균 단가를 채웁니다. 이 재조회가
// 실패하거나 응답의 avgPrice 가 비어 있으면 주문 결과(OrderID/Status/ExecutedQty
// 등)는 받은 그대로 두고 원인만 FuturesOrder.AvgPriceLookupError 에 담아
// 반환합니다. 주문은 이미 접수·체결된 것이므로 이때도 error 는 nil 이며,
// 호출자는 주문 실패로 취급하거나 다시 주문하지 말고 AvgPriceLookupError 로
// 재조회 실패를 확인한 뒤 GetOrder 로 체결가를 다시 확인해야 합니다.
func (c *FuturesClient) NewOrder(ctx context.Context, req *FuturesNewOrderRequest) (*FuturesOrder, error) {
	if err := validateFuturesNewOrder(req); err != nil {
		return nil, err
	}

	var result FuturesOrder
	if err := c.DoQuery(ctx, http.MethodPost, true, "/fapi/v1/order", futuresNewOrderQuery(req), &result); err != nil {
		return nil, err
	}

	// 시장가 주문의 즉시 응답은 avgPrice/cumQuote 를 비워서 돌려줍니다.
	// RESULT 를 요청해도 마찬가지입니다 (실측 확인). 그대로 넘기면 호출자가
	// 체결 단가를 0 으로 읽어 손익을 진입가 전액만큼 부풀립니다.
	// 주문 ID 가 있으므로 호출자의 ctx 로 한 번 재조회해 실제 평균 단가를
	// 채우고, 조회 실패나 빈 avgPrice 는 주문 결과를 유지한 채
	// AvgPriceLookupError 에 원인만 남깁니다.
	if result.OrderID != 0 && result.AvgPrice == "" && result.Status == OrderStatusFilled {
		filled, err := c.GetOrder(ctx, result.Symbol, result.OrderID, "")
		if err != nil {
			result.AvgPriceLookupError = fmt.Errorf("체결 평균 단가 재조회 실패: %w", err)
		} else if filled.AvgPrice == "" {
			result.AvgPriceLookupError = errors.New("체결 평균 단가를 재조회했지만 avgPrice가 비어 있습니다")
		} else {
			result.AvgPrice = filled.AvgPrice
			if result.CumQuote == "" {
				result.CumQuote = filled.CumQuote
			}
		}
	}

	return &result, nil
}

func validateFuturesNewOrder(req *FuturesNewOrderRequest) error {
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
	if req.Quantity == "" {
		return errMissing("quantity")
	}
	switch req.Side {
	case FuturesSideBuy, FuturesSideSell:
	default:
		return fmt.Errorf("side 는 %s 또는 %s 여야 합니다", FuturesSideBuy, FuturesSideSell)
	}
	switch req.Type {
	case FuturesOrderTypeLimit:
		if req.TimeInForce == "" {
			return errMissing("timeInForce")
		}
		if req.Price == "" {
			return errMissing("price")
		}
	case FuturesOrderTypeMarket:
		// 시장가는 가격을 받지 않습니다.
	default:
		return fmt.Errorf("type 은 %s 또는 %s 여야 합니다", FuturesOrderTypeLimit, FuturesOrderTypeMarket)
	}
	// 헤지 모드에서 reduceOnly 를 보내면 서버가 -1106 으로 거부합니다.
	if req.ReduceOnly != "" && req.PositionSide != "" && req.PositionSide != PositionSideBoth {
		return errExclusive("reduceOnly", "positionSide (헤지 모드)")
	}
	if _, err := strconv.ParseFloat(req.Quantity, 64); err != nil {
		return fmt.Errorf("quantity 는 숫자여야 합니다: %w", err)
	}
	return nil
}

func futuresNewOrderQuery(req *FuturesNewOrderRequest) map[string]any {
	query := map[string]any{
		"symbol":   req.Symbol,
		"side":     req.Side,
		"type":     req.Type,
		"quantity": req.Quantity,
	}
	if req.PositionSide != "" {
		query["positionSide"] = req.PositionSide
	}
	if req.TimeInForce != "" {
		query["timeInForce"] = req.TimeInForce
	}
	if req.Price != "" {
		query["price"] = req.Price
	}
	if req.ReduceOnly != "" {
		query["reduceOnly"] = req.ReduceOnly
	}
	if req.NewClientOrderID != "" {
		query["newClientOrderId"] = req.NewClientOrderID
	}
	if req.NewOrderRespType != "" {
		query["newOrderRespType"] = req.NewOrderRespType
	}
	if req.WorkingType != "" {
		query["workingType"] = req.WorkingType
	}
	return query
}

// GetOrder 는 선물 주문 하나의 상태를 조회합니다. (GET /fapi/v1/order, 서명 필요)
// orderId 와 origClientOrderId 중 정확히 하나를 넘겨야 합니다.
func (c *FuturesClient) GetOrder(ctx context.Context, symbol string, orderID int64, origClientOrderID string) (*FuturesOrder, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}
	if orderID == 0 && origClientOrderID == "" {
		return nil, errMissingOneOf("orderId", "origClientOrderId")
	}

	query := map[string]any{"symbol": symbol}
	if orderID != 0 {
		query["orderId"] = strconv.FormatInt(orderID, 10)
	} else {
		query["origClientOrderId"] = origClientOrderID
	}

	var result FuturesOrder
	if err := c.DoQuery(ctx, http.MethodGet, true, "/fapi/v1/order", query, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// CancelOrder 는 미체결 선물 주문을 취소합니다. (DELETE /fapi/v1/order, 서명 필요)
func (c *FuturesClient) CancelOrder(ctx context.Context, symbol string, orderID int64) (*FuturesOrder, error) {
	if symbol == "" {
		return nil, errMissing("symbol")
	}
	if orderID == 0 {
		return nil, errMissing("orderId")
	}

	var result FuturesOrder
	if err := c.DoQuery(ctx, http.MethodDelete, true, "/fapi/v1/order",
		map[string]any{"symbol": symbol, "orderId": strconv.FormatInt(orderID, 10)}, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// FuturesPosition 은 포지션 위험 정보입니다. (GET /fapi/v2/positionRisk)
type FuturesPosition struct {
	Symbol           string `json:"symbol"`
	PositionSide     string `json:"positionSide"`
	PositionAmt      string `json:"positionAmt"`
	EntryPrice       string `json:"entryPrice"`
	MarkPrice        string `json:"markPrice"`
	UnRealizedProfit string `json:"unRealizedProfit"`
	LiquidationPrice string `json:"liquidationPrice"`
	Leverage         string `json:"leverage"`
}

// GetPositionRisk 는 선물 포지션 정보를 조회합니다. (GET /fapi/v2/positionRisk, 서명 필요)
func (c *FuturesClient) GetPositionRisk(ctx context.Context, symbol string) ([]FuturesPosition, error) {
	query := map[string]any{}
	if symbol != "" {
		query["symbol"] = symbol
	}

	var result []FuturesPosition
	if err := c.DoQuery(ctx, http.MethodGet, true, "/fapi/v2/positionRisk", query, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// SetLeverage 는 심볼의 초기 레버리지를 설정합니다. (POST /fapi/v1/leverage, 서명 필요)
// 포지션이나 미체결 주문이 있으면 서버가 거부합니다.
func (c *FuturesClient) SetLeverage(ctx context.Context, symbol string, leverage int) (int, error) {
	if symbol == "" {
		return 0, errMissing("symbol")
	}
	if leverage <= 0 {
		return 0, fmt.Errorf("leverage 는 1 이상이어야 합니다")
	}

	var result struct {
		Leverage    int    `json:"leverage"`
		MaxNotional string `json:"maxNotionalValue"`
		Symbol      string `json:"symbol"`
	}
	if err := c.DoQuery(ctx, http.MethodPost, true, "/fapi/v1/leverage",
		map[string]any{"symbol": symbol, "leverage": strconv.Itoa(leverage)}, &result); err != nil {
		return 0, err
	}

	return result.Leverage, nil
}

// FuturesAccount 는 USDⓈ-M 선물 지갑 상태입니다. (GET /fapi/v2/account)
type FuturesAccount struct {
	TotalWalletBalance    string           `json:"totalWalletBalance"`    // 지갑 잔고 (USDT)
	TotalUnrealizedProfit string           `json:"totalUnrealizedProfit"` // 미실현 손익 합계
	TotalMarginBalance    string           `json:"totalMarginBalance"`    // 지갑 + 미실현
	AvailableBalance      string           `json:"availableBalance"`      // 새 주문에 쓸 수 있는 금액
	TotalInitialMargin    string           `json:"totalInitialMargin"`    // 사용 중 증거금
	TotalMaintMargin      string           `json:"totalMaintMargin"`      // 유지 증거금 (이 아래면 청산 위험)
	Assets                []FuturesBalance `json:"assets"`
}

// FuturesBalance 은 지갑 안의 자산 한 종류입니다.
// exchangeInfo 의 FuturesAsset(증거금 자산 여부)과 다른 구조입니다.
type FuturesBalance struct {
	Asset            string `json:"asset"`            // 예: USDT
	WalletBalance    string `json:"walletBalance"`    // 지갑 잔고
	AvailableBalance string `json:"availableBalance"` // 주문 가능
	UnrealizedProfit string `json:"unrealizedProfit"` // 미실현 손익
	MarginBalance    string `json:"marginBalance"`    // 지갑 + 미실현
}

// GetAccount 는 선물 지갑 잔고를 조회합니다. (GET /fapi/v2/account, 서명 필요)
//
// 잔고가 0 이면 숏 주문이 거부되므로, 진입 전에 실제로 주문 가능한
// 금액이 있는지 확인하는 용도로 씁니다.
func (c *FuturesClient) GetAccount(ctx context.Context) (*FuturesAccount, error) {
	var result FuturesAccount
	if err := c.DoQuery(ctx, http.MethodGet, true, "/fapi/v2/account", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetPositionMode 는 계좌의 포지션 모드를 읽습니다. (GET /fapi/v1/positionSide/dual, 서명 필요)
//
// true 면 헤지 모드(dualSidePosition), false 면 원웨이 모드입니다.
// 이 값이 주문의 positionSide 와 어긋나면 서버가 거부하거나, 원웨이에서
// 숏 주문이 기존 롱을 줄이는 식으로 **의도와 다른 방향**으로 처리됩니다.
func (c *FuturesClient) GetPositionMode(ctx context.Context) (bool, error) {
	var result struct {
		DualSidePosition bool `json:"dualSidePosition"`
	}
	if err := c.DoQuery(ctx, http.MethodGet, true, "/fapi/v1/positionSide/dual", nil, &result); err != nil {
		return false, err
	}
	return result.DualSidePosition, nil
}
