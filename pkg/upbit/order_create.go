package upbit

import (
	"context"
	"fmt"
	"net/http"
)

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
