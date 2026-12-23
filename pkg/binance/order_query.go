package binance

import (
	"context"
	"fmt"
	"net/http"
	"sort"
)

const (
	// defaultOrdersLimit 은 /api/v3/allOrders 의 문서 기본값입니다. (최대 1000)
	defaultOrdersLimit = 500
	// maxOrdersLimit 은 /api/v3/allOrders 의 문서 최대 limit 입니다.
	maxOrdersLimit = 1000
)

// PreventedMatch 는 STP(자기거래 방지)로 차단된 매칭 상세입니다.
// FULL 주문 응답의 preventedMatches[] 와 GET /api/v3/myPreventedMatches 항목에 해당합니다.
type PreventedMatch struct {
	Symbol                           string `json:"symbol"`                           // 심볼
	PreventedMatchID                 int64  `json:"preventedMatchId"`                 // 방지된 매칭 ID
	TakerOrderID                     int64  `json:"takerOrderId"`                     // 테이커 주문 ID
	MakerSymbol                      string `json:"makerSymbol"`                      // 메이커 심볼
	MakerOrderID                     int64  `json:"makerOrderId"`                     // 메이커 주문 ID
	TradeGroupID                     int64  `json:"tradeGroupId"`                     // 트레이드 그룹 ID (-1 이면 미설정)
	SelfTradePreventionMode          string `json:"selfTradePreventionMode"`          // 자기거래 방지 모드
	Price                            string `json:"price"`                            // 매칭 가격
	TakerPreventedQuantity           string `json:"takerPreventedQuantity"`           // 테이커 측 방지 수량
	MakerPreventedQuantity           string `json:"makerPreventedQuantity"`           // 메이커 측 방지 수량
	EffectiveSelfTradePreventionMode string `json:"effectiveSelfTradePreventionMode"` // 실제 적용된 자기거래 방지 모드 (주문 모드와 다를 때만)
	TransactTime                     int64  `json:"transactTime"`                     // 매칭 시각 (ms)
}

// Order 는 주문 정보입니다. (GET /api/v3/order, GET /api/v3/allOrders, GET /api/v3/openOrders)
// Upbit 의 Order 에 대응합니다.
type Order struct {
	Symbol                  string           `json:"symbol"`                  // 심볼
	OrderID                 int64            `json:"orderId"`                 // 주문 ID
	OrderListID             int64            `json:"orderListId"`             // 주문 목록 ID (단일 주문은 -1)
	ClientOrderID           string           `json:"clientOrderId"`           // 클라이언트 주문 ID
	OrigClientOrderID       string           `json:"origClientOrderId"`       // 취소 응답에만 존재하는 원 주문 클라이언트 ID
	Price                   string           `json:"price"`                   // 주문 단가
	OrigQty                 string           `json:"origQty"`                 // 주문 수량
	ExecutedQty             string           `json:"executedQty"`             // 체결 수량
	OrigQuoteOrderQty       string           `json:"origQuoteOrderQty"`       // 주문 금액
	CummulativeQuoteQty     string           `json:"cummulativeQuoteQty"`     // 누적 체결 금액
	Status                  string           `json:"status"`                  // 주문 상태 (OrderStatus*)
	TimeInForce             string           `json:"timeInForce"`             // 체결 조건
	Type                    string           `json:"type"`                    // 주문 유형
	Side                    string           `json:"side"`                    // 주문 방향
	StopPrice               string           `json:"stopPrice"`               // 트리거 가격
	IcebergQty              string           `json:"icebergQty"`              // 아이스버그 수량
	Time                    int64            `json:"time"`                    // 주문 생성 시각 (ms)
	UpdateTime              int64            `json:"updateTime"`              // 최종 갱신 시각 (ms)
	IsWorking               bool             `json:"isWorking"`               // 주문이 현재 동작 중인지
	WorkingTime             int64            `json:"workingTime"`             // 주문 활성화 시각 (ms)
	SelfTradePreventionMode string           `json:"selfTradePreventionMode"` // 자기거래 방지 모드
	PreventedMatchID        int64            `json:"preventedMatchId"`        // STP 로 만료된 경우 매칭 ID
	PreventedQuantity       string           `json:"preventedQuantity"`       // STP 로 만료된 수량
	ExpiryReason            string           `json:"expiryReason"`            // 주문 만료 사유
	PreventedMatches        []PreventedMatch `json:"preventedMatches"`        // STP 로 방지된 매칭 상세 (FULL 응답)
}

// GetOrderChanceRequest 는 주문 가능 정보 조회 요청입니다.
type GetOrderChanceRequest struct {
	Symbol string `json:"symbol"` // 심볼 (필수)
}

// OrderChance 는 심볼 거래 규칙과 현물 계정 수수료율입니다.
// Upbit 의 GetOrderChance(수수료율 + 계좌 상태)에 대응하며,
// Binance 는 GET /api/v3/account/commission 과 GET /api/v3/exchangeInfo 로 이를 구성합니다.
type OrderChance struct {
	Symbol    string      `json:"symbol"`    // 심볼
	MakerFee  string      `json:"makerFee"`  // 메이커 수수료율
	TakerFee  string      `json:"takerFee"`  // 테이커 수수료율
	BuyerFee  string      `json:"buyerFee"`  // 매수 수수료율
	SellerFee string      `json:"sellerFee"` // 매도 수수료율
	Rules     SymbolRules `json:"rules"`     // 주문 규칙 (tickSize/stepSize/minNotional)
}

// GetOrderChance 는 심볼의 주문 가능 정보(수수료율 + 주문 규칙)를 조회합니다.
// 내부적으로 /api/v3/account/commission(가중치 20) + /api/v3/exchangeInfo(가중치 20) 를 호출합니다.
// 상장되지 않은 심볼이면 ErrNotFound 를 반환합니다.
func (c *Client) GetOrderChance(ctx context.Context, req *GetOrderChanceRequest) (*OrderChance, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	commission, err := c.GetCommission(ctx, req.Symbol)
	if err != nil {
		return nil, err
	}

	rules, err := c.ListSymbolRules(ctx, []string{req.Symbol})
	if err != nil {
		return nil, err
	}

	// 심볼이 상장돼 있지 않으면 수수료만 있고 거래 규칙이 없는 상태가 됩니다.
	// 0 값 Rules 를 nil 에러로 돌려주면 호출 측이 tickSize="" 로 주문을 만들어 서버에서 거부됩니다.
	if len(rules) == 0 {
		return nil, errNotFoundf("심볼 %s 의 거래 규칙이 없습니다", req.Symbol)
	}

	return &OrderChance{
		Symbol:    req.Symbol,
		MakerFee:  commission.StandardCommission.Maker,
		TakerFee:  commission.StandardCommission.Taker,
		BuyerFee:  commission.StandardCommission.Buyer,
		SellerFee: commission.StandardCommission.Seller,
		Rules:     rules[0],
	}, nil
}

// GetOrderRequest 는 개별 주문 조회 요청입니다.
type GetOrderRequest struct {
	Symbol            string `json:"symbol"`            // 심볼 (필수)
	OrderID           int64  `json:"orderId"`           // 주문 ID
	OrigClientOrderID string `json:"origClientOrderId"` // 클라이언트 주문 ID (OrderID 와 택1)
}

// GetOrder 는 개별 주문을 조회합니다. (GET /api/v3/order)
// 요청 가중치: 4.
func (c *Client) GetOrder(ctx context.Context, req *GetOrderRequest) (*Order, error) {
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

	var order Order
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/order", query, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// ListOrdersByIdsRequest 는 심볼 단위 주문 목록 조회 요청입니다.
// Upbit 의 ListOrdersByIds(UUID 목록 조회)에 해당하는 Binance 방식은
// 심볼의 전체 주문 이력 조회입니다.
type ListOrdersByIdsRequest struct {
	Symbol    string `json:"symbol"`    // 심볼 (필수)
	OrderID   int64  `json:"orderId"`   // 이 ID 이상의 주문만 조회
	StartTime int64  `json:"startTime"` // 조회 시작 시각 (ms)
	EndTime   int64  `json:"endTime"`   // 조회 종료 시각 (ms)
	Limit     int    `json:"limit"`     // 개수 (기본 500, 최대 1000)
}

// ListOrdersByIds 는 심볼의 전체 주문(활성/취소/체결)을 조회합니다. (GET /api/v3/allOrders)
// 요청 가중치: 20.
func (c *Client) ListOrdersByIds(ctx context.Context, req *ListOrdersByIdsRequest) ([]Order, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	query := map[string]any{"symbol": req.Symbol}
	if req.OrderID != 0 {
		query["orderId"] = req.OrderID
	}
	if req.StartTime > 0 {
		query["startTime"] = req.StartTime
	}
	if req.EndTime > 0 {
		query["endTime"] = req.EndTime
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}

	var orders []Order
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/allOrders", query, &orders); err != nil {
		return nil, err
	}

	return orders, nil
}

// ListOpenOrdersRequest 는 미체결 주문 조회 요청입니다.
type ListOpenOrdersRequest struct {
	Symbol string `json:"symbol"` // 심볼 (생략 시 전체 심볼, 가중치 80)
}

// ListOpenOrders 는 미체결 주문 목록을 조회합니다. (GET /api/v3/openOrders)
// 요청 가중치: 심볼 지정 시 6, 생략 시 80.
func (c *Client) ListOpenOrders(ctx context.Context, req *ListOpenOrdersRequest) ([]Order, error) {
	query := map[string]any{}
	if req != nil && req.Symbol != "" {
		query["symbol"] = req.Symbol
	}

	var orders []Order
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/openOrders", query, &orders); err != nil {
		return nil, err
	}

	return orders, nil
}

// ListClosedOrdersRequest 는 종료 주문 목록 조회 요청입니다.
// Binance 에는 종료 주문 전용 엔드포인트가 없어 allOrders 결과를 상태로 필터링합니다.
type ListClosedOrdersRequest struct {
	Symbol    string   `json:"symbol"`    // 심볼 (필수)
	States    []string `json:"states"`    // 포함할 상태 (기본: FILLED, CANCELED, EXPIRED, REJECTED)
	StartTime int64    `json:"startTime"` // 조회 시작 시각 (ms)
	EndTime   int64    `json:"endTime"`   // 조회 종료 시각 (ms)
	Limit     int      `json:"limit"`     // 개수 (기본 500, 최대 1000)
}

// ListClosedOrders 는 종료된 주문 목록을 조회합니다. (GET /api/v3/allOrders + 상태 필터)
//
// allOrders 는 상태 필터를 지원하지 않고 "최근 주문" 부터 limit 개만 돌려주므로,
// 한 번의 응답만 걸러내면 최근 미체결 주문이 limit 을 채울 때 종료 주문이 0건으로 보입니다.
// 그래서 endTime 을 뒤로 밀며 필요한 개수를 모을 때까지 페이지를 거슬러 올라갑니다.
// 같은 밀리초에 주문이 여러 개면 endTime 을 oldest-1ms 로 되돌리지 않고 경계 밀리초를
// 포함해 다시 조회하며 orderId 로 중복을 제거합니다. 페이지 요청은 문서 최대인 1000건을
// 넘지 않고, 그 안에서 경계 밀리초 주문을 모두 모으지 못하면 오류를 돌려줍니다.
// 각 페이지는 최신 limit 건을 고른 뒤 오래된 주문부터 돌려줄 수 있으므로, 페이지 순서에
// 기대지 않고 지금까지 모은 종료 주문 중 최신 limit 건을 고른 뒤 시각과 주문 ID 오름차순으로
// 정렬해 돌려줍니다.
func (c *Client) ListClosedOrders(ctx context.Context, req *ListClosedOrdersRequest) ([]Order, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	states := req.States
	if len(states) == 0 {
		states = []string{OrderStatusFilled, OrderStatusCanceled, OrderStatusExpired, OrderStatusRejected, OrderStatusExpiredInMatch}
	}

	allowed := make(map[string]struct{}, len(states))
	for _, state := range states {
		allowed[state] = struct{}{}
	}

	limit := req.Limit
	if limit <= 0 {
		limit = defaultOrdersLimit
	}

	pageSize := limit
	if pageSize > maxOrdersLimit {
		pageSize = maxOrdersLimit
	}

	closed := make([]Order, 0, limit)
	seen := make(map[int64]struct{})
	seenAt := make(map[int64]int)

	endTime := req.EndTime
	pageLimit := pageSize
	resolvingBoundary := false

	for {
		page, err := c.ListOrdersByIds(ctx, &ListOrdersByIdsRequest{
			Symbol:    req.Symbol,
			StartTime: req.StartTime,
			EndTime:   endTime,
			Limit:     pageLimit,
		})
		if err != nil {
			return nil, err
		}

		newOrders := 0
		for _, order := range page {
			if _, ok := seen[order.OrderID]; ok {
				continue
			}
			seen[order.OrderID] = struct{}{}
			seenAt[order.Time]++
			newOrders++
			if _, ok := allowed[order.Status]; !ok {
				continue
			}
			closed = append(closed, order)
		}

		if len(closed) >= limit {
			return trimNewestClosedOrders(closed, limit), nil
		}

		if newOrders == 0 {
			// 경계 밀리초를 포함해 다시 물었는데도 새 주문이 없고 페이지가 가득 찼다면
			// 최대 페이지(1000건) 안에서 그 밀리초 주문을 모두 모을 수 없다는 뜻입니다.
			if resolvingBoundary && len(page) == pageLimit {
				return nil, fmt.Errorf("같은 밀리초(%d) 주문을 모두 모을 수 없습니다 (페이지 최대 %d건)", endTime, maxOrdersLimit)
			}
			return trimNewestClosedOrders(closed, limit), nil
		}

		// 덜 채워진 페이지는 더 볼 과거가 없다는 뜻입니다.
		if len(page) < pageLimit {
			return trimNewestClosedOrders(closed, limit), nil
		}

		oldest := page[0].Time
		for _, order := range page[1:] {
			if order.Time < oldest {
				oldest = order.Time
			}
		}
		if oldest <= 0 {
			return trimNewestClosedOrders(closed, limit), nil
		}
		if req.StartTime > 0 && oldest < req.StartTime {
			return trimNewestClosedOrders(closed, limit), nil
		}
		if req.EndTime > 0 && oldest > req.EndTime {
			return trimNewestClosedOrders(closed, limit), nil
		}

		// 경계 밀리초를 포함해 다시 조회하고 이미 본 같은 시각 주문 수만큼 페이지를 키운다.
		nextLimit := pageSize + seenAt[oldest]
		if nextLimit > maxOrdersLimit {
			nextLimit = maxOrdersLimit
		}
		endTime = oldest
		pageLimit = nextLimit
		resolvingBoundary = true
	}
}

// trimNewestClosedOrders 는 지금까지 모은 종료 주문 중 최신 limit 건만 남기고
// 시각, 주문 ID 오름차순(오래된 순)으로 정렬합니다.
// allOrders 페이지는 최신 limit 건을 고른 뒤 오래된 순으로 돌려줄 수 있어, 페이지를 받은
// 순서대로 앞쪽부터 채우면 같은 페이지 안의 더 최신 주문을 놓칠 수 있습니다.
func trimNewestClosedOrders(orders []Order, limit int) []Order {
	sort.Slice(orders, func(i, j int) bool {
		if orders[i].Time != orders[j].Time {
			return orders[i].Time < orders[j].Time
		}
		return orders[i].OrderID < orders[j].OrderID
	})
	if len(orders) > limit {
		orders = orders[len(orders)-limit:]
	}
	return orders
}

// MyTrade 는 계정 체결 내역입니다. (GET /api/v3/myTrades)
type MyTrade struct {
	Symbol          string `json:"symbol"`          // 심볼
	ID              int64  `json:"id"`              // 체결 ID
	OrderID         int64  `json:"orderId"`         // 주문 ID
	OrderListID     int64  `json:"orderListId"`     // 주문 목록 ID
	Price           string `json:"price"`           // 체결 가격
	Qty             string `json:"qty"`             // 체결 수량
	QuoteQty        string `json:"quoteQty"`        // 체결 금액
	Commission      string `json:"commission"`      // 수수료
	CommissionAsset string `json:"commissionAsset"` // 수수료 자산
	Time            int64  `json:"time"`            // 체결 시각 (ms)
	IsBuyer         bool   `json:"isBuyer"`         // 매수 여부
	IsMaker         bool   `json:"isMaker"`         // 메이커 여부
	IsBestMatch     bool   `json:"isBestMatch"`     // 최적 매칭 여부
}

// ListMyTradesRequest 는 계정 체결 내역 조회 요청입니다.
type ListMyTradesRequest struct {
	Symbol    string `json:"symbol"`    // 심볼 (필수)
	OrderID   int64  `json:"orderId"`   // 특정 주문의 체결만 조회
	StartTime int64  `json:"startTime"` // 조회 시작 시각 (ms)
	EndTime   int64  `json:"endTime"`   // 조회 종료 시각 (ms)
	FromID    int64  `json:"fromId"`    // 이 체결 ID 이상만 조회
	Limit     int    `json:"limit"`     // 개수 (기본 500, 최대 1000)
}

// ListMyTrades 는 계정의 체결 내역을 조회합니다. (GET /api/v3/myTrades)
// 요청 가중치: orderId 지정 시 5, 아니면 20.
func (c *Client) ListMyTrades(ctx context.Context, req *ListMyTradesRequest) ([]MyTrade, error) {
	if req == nil || req.Symbol == "" {
		return nil, errMissing("symbol")
	}

	query := map[string]any{"symbol": req.Symbol}
	if req.OrderID != 0 {
		query["orderId"] = req.OrderID
	}
	if req.StartTime > 0 {
		query["startTime"] = req.StartTime
	}
	if req.EndTime > 0 {
		query["endTime"] = req.EndTime
	}
	if req.FromID != 0 {
		query["fromId"] = req.FromID
	}
	if req.Limit > 0 {
		query["limit"] = req.Limit
	}

	var trades []MyTrade
	if err := c.DoQuery(ctx, http.MethodGet, true, "/api/v3/myTrades", query, &trades); err != nil {
		return nil, err
	}

	return trades, nil
}
