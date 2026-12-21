package binance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// validateFuturesNewOrder 는 서버가 거부할 조합을 요청 전에 막아야 합니다.
func TestValidateFuturesNewOrder(t *testing.T) {
	base := func() *FuturesNewOrderRequest {
		return &FuturesNewOrderRequest{
			Symbol: "BTCUSDT", Side: FuturesSideSell,
			Type: FuturesOrderTypeLimit, TimeInForce: TimeInForceGTC,
			Quantity: "0.001", Price: "60000",
		}
	}

	cases := []struct {
		name    string
		mutate  func(*FuturesNewOrderRequest)
		wantErr string
	}{
		{"정상 지정가", func(r *FuturesNewOrderRequest) {}, ""},
		{"정상 시장가", func(r *FuturesNewOrderRequest) {
			r.Type = FuturesOrderTypeMarket
			r.TimeInForce = ""
			r.Price = ""
		}, ""},
		{"symbol 없음", func(r *FuturesNewOrderRequest) { r.Symbol = "" }, "symbol"},
		{"side 오류", func(r *FuturesNewOrderRequest) { r.Side = "HOLD" }, "side 는"},
		{"지정가에 price 없음", func(r *FuturesNewOrderRequest) { r.Price = "" }, "price"},
		{"지정가에 timeInForce 없음", func(r *FuturesNewOrderRequest) { r.TimeInForce = "" }, "timeInForce"},
		{"수량 숫자 아님", func(r *FuturesNewOrderRequest) { r.Quantity = "abc" }, "숫자"},
		// 헤지 모드에서 reduceOnly 를 보내면 서버가 -1106 으로 거부합니다.
		{"헤지모드+reduceOnly", func(r *FuturesNewOrderRequest) {
			r.PositionSide = PositionSideShort
			r.ReduceOnly = "true"
		}, "함께 사용할 수 없습니다"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := base()
			c.mutate(req)
			err := validateFuturesNewOrder(req)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("에러 없어야 하는데: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("에러가 나야 하는데 nil 입니다 (want %q)", c.wantErr)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %q; %q 를 포함해야 합니다", err.Error(), c.wantErr)
			}
		})
	}
}

// 숏 진입은 side=SELL 이어야 합니다. BUY 로 나가면 헤지가 아니라 반대 방향 베팅이 됩니다.
func TestFuturesShortIsSell(t *testing.T) {
	if FuturesSideSell != "SELL" {
		t.Fatalf("숏 진입 방향 상수 = %q; SELL 이어야 합니다", FuturesSideSell)
	}
}

func TestFuturesNewOrderQuery(t *testing.T) {
	q := futuresNewOrderQuery(&FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideSell, PositionSide: PositionSideShort,
		Type: FuturesOrderTypeLimit, TimeInForce: TimeInForceGTC,
		Quantity: "0.001", Price: "60000", NewClientOrderID: "h-1-s",
		NewOrderRespType: FuturesRespTypeRESULT,
	})
	want := map[string]string{
		"symbol": "BTCUSDT", "side": "SELL", "positionSide": "SHORT",
		"type": "LIMIT", "timeInForce": "GTC", "quantity": "0.001",
		"price": "60000", "newClientOrderId": "h-1-s", "newOrderRespType": "RESULT",
	}
	for k, v := range want {
		if got, _ := q[k].(string); got != v {
			t.Errorf("query[%q] = %q; want %q", k, got, v)
		}
	}
	if _, ok := q["reduceOnly"]; ok {
		t.Error("헤지 모드에서 reduceOnly 를 보내면 안 됩니다")
	}
}

// # 회귀: 시장가 주문의 즉시 응답은 avgPrice 를 비워서 온다
//
// RESULT 를 요청해도 비어 옵니다(실측: status=FILLED, avgPrice="").
// 호출자가 그 값을 그대로 쓰면 체결 단가가 0 이 되고, 숏 손익이
// 진입가 전액만큼 이익으로 부풀려집니다. 주문 ID 로 재조회해 채웁니다.
func TestNewOrder_FillsAvgPriceFromFollowUpQuery(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			// 즉시 응답: 체결됐지만 단가가 비어 있음 (실제 거래소 동작)
			_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED",
				"executedQty":"0.002","origQty":"0.002","avgPrice":"","cumQuote":""}`))
			return
		}
		// 재조회: 실제 단가가 채워져 있음
		_, _ = w.Write([]byte(`{"orderId":777,"symbol":"BTCUSDT","status":"FILLED",
			"executedQty":"0.002","origQty":"0.002","avgPrice":"58021.70","cumQuote":"116.0434"}`))
	}))
	defer srv.Close()

	c := NewFuturesClient("k", "s")
	c.BaseUrl = srv.URL
	o, err := c.NewOrder(context.Background(), &FuturesNewOrderRequest{
		Symbol: "BTCUSDT", Side: FuturesSideBuy, Type: FuturesOrderTypeMarket, Quantity: "0.002",
	})
	if err != nil {
		t.Fatalf("주문: %v", err)
	}
	if o.AvgPrice != "58021.70" {
		t.Fatalf("avgPrice 가 채워지지 않았습니다: %q (재조회 %d회)", o.AvgPrice, len(paths))
	}
	if o.CumQuote != "116.0434" {
		t.Fatalf("cumQuote 가 채워지지 않았습니다: %q", o.CumQuote)
	}
}
