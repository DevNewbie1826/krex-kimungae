package binance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

const preventedMatchesJSON = `[
	{
		"symbol": "BTCUSDT",
		"preventedMatchId": 0,
		"takerOrderId": 5,
		"makerSymbol": "BTCUSDT",
		"makerOrderId": 2,
		"tradeGroupId": 1,
		"selfTradePreventionMode": "EXPIRE_MAKER",
		"price": "1.20000000",
		"takerPreventedQuantity": "0.50000000",
		"makerPreventedQuantity": "1.20000000",
		"effectiveSelfTradePreventionMode": "DECREMENT",
		"transactTime": 1669101687094
	},
	{
		"symbol": "BTCUSDT",
		"preventedMatchId": 1,
		"takerOrderId": 5,
		"makerSymbol": "BTCUSDT",
		"makerOrderId": 3,
		"tradeGroupId": -1,
		"selfTradePreventionMode": "EXPIRE_BOTH",
		"price": "1.10000000",
		"takerPreventedQuantity": "0.70000000",
		"makerPreventedQuantity": "1.30000000",
		"effectiveSelfTradePreventionMode": "EXPIRE_BOTH",
		"transactTime": 1669101687095
	}
]`

const newOrderBaseJSON = `{"symbol":"BTCUSDT","orderId":28,"orderListId":-1,"clientOrderId":"6gCrw2kRUAF9CvJDGP16IP","transactTime":1507725176595,"price":"1.00000000","origQty":"10.00000000","executedQty":"10.00000000","origQuoteOrderQty":"0.000000","cummulativeQuoteQty":"10.00000000","status":"FILLED","timeInForce":"GTC","type":"MARKET","side":"SELL","workingTime":1507725176595,"selfTradePreventionMode":"EXPIRE_MAKER","fills":[{"price":"4000.00000000","qty":"1.00000000","commission":"4.00000000","commissionAsset":"USDT","tradeId":56}]`

const newOrderBodyWithPreventedMatches = newOrderBaseJSON + `,"preventedMatches":` + preventedMatchesJSON + `}`

const orderBaseJSON = `{"symbol":"BTCUSDT","orderId":5,"orderListId":7,"clientOrderId":"myOrder1","origClientOrderId":"orig-1","price":"1.00000000","origQty":"3.00000000","executedQty":"0.00000000","origQuoteOrderQty":"0.000000","cummulativeQuoteQty":"0.00000000","status":"EXPIRED_IN_MATCH","timeInForce":"GTC","type":"LIMIT","side":"SELL","stopPrice":"0.00000000","icebergQty":"0.00000000","time":1670217957498,"updateTime":1670217957499,"isWorking":false,"workingTime":1670217957498,"selfTradePreventionMode":"EXPIRE_MAKER","preventedMatchId":2,"preventedQuantity":"1.50000000","expiryReason":"INSUFFICIENT_LIQUIDITY"`

const orderBodyWithPreventedMatches = orderBaseJSON + `,"preventedMatches":` + preventedMatchesJSON + `}`

const exchangeInfoWithMarketLotSize = `{"timezone":"UTC","serverTime":1,"rateLimits":[],"exchangeFilters":[],"symbols":[
	{"symbol":"BTCUSDT","status":"TRADING","baseAsset":"BTC","quoteAsset":"USDT","filters":[
		{"filterType":"PRICE_FILTER","minPrice":"0.01000000","maxPrice":"1000000.00000000","tickSize":"0.01000000"},
		{"filterType":"LOT_SIZE","minQty":"0.00001000","maxQty":"9000.00000000","stepSize":"0.00001000"},
		{"filterType":"MARKET_LOT_SIZE","minQty":"0.00100000","maxQty":"100000.00000000","stepSize":"0.00100000"},
		{"filterType":"NOTIONAL","minNotional":"5.00000000"}
	]},
	{"symbol":"ETHUSDT","status":"TRADING","baseAsset":"ETH","quoteAsset":"USDT","filters":[
		{"filterType":"PRICE_FILTER","minPrice":"0.01000000","maxPrice":"100000.00000000","tickSize":"0.01000000"},
		{"filterType":"LOT_SIZE","minQty":"0.00010000","maxQty":"100000.00000000","stepSize":"0.00010000"},
		{"filterType":"NOTIONAL","minNotional":"5.00000000"}
	]}
]}`

func TestPreventedMatchesResponseFields(t *testing.T) {
	t.Run("struct shape", func(t *testing.T) {
		pmType := requirePreventedMatchesField(t, reflect.TypeOf(binance.NewOrderResponse{}), "NewOrderResponse")
		requirePreventedMatchesField(t, reflect.TypeOf(binance.Order{}), "Order")

		wantFields := []struct {
			name string
			tag  string
			kind reflect.Kind
		}{
			{"Symbol", "symbol", reflect.String},
			{"PreventedMatchID", "preventedMatchId", reflect.Int64},
			{"TakerOrderID", "takerOrderId", reflect.Int64},
			{"MakerSymbol", "makerSymbol", reflect.String},
			{"MakerOrderID", "makerOrderId", reflect.Int64},
			{"TradeGroupID", "tradeGroupId", reflect.Int64},
			{"SelfTradePreventionMode", "selfTradePreventionMode", reflect.String},
			{"Price", "price", reflect.String},
			{"TakerPreventedQuantity", "takerPreventedQuantity", reflect.String},
			{"MakerPreventedQuantity", "makerPreventedQuantity", reflect.String},
			{"EffectiveSelfTradePreventionMode", "effectiveSelfTradePreventionMode", reflect.String},
			{"TransactTime", "transactTime", reflect.Int64},
		}
		for _, want := range wantFields {
			requireJSONField(t, pmType, want.name, want.tag, want.kind)
		}
	})

	t.Run("NewOrder multiple items", func(t *testing.T) {
		var requests atomic.Int64
		srv := newJSONStub(t, http.MethodPost, "/api/v3/order", newOrderBodyWithPreventedMatches, &requests)
		client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))

		start := time.Now()
		resp, err := client.NewOrder(context.Background(), &binance.NewOrderRequest{
			Symbol: "BTCUSDT", Side: binance.SideSell, Type: binance.OrderTypeLimit,
			TimeInForce: binance.TimeInForceGTC, Quantity: "10", Price: "1",
		})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("NewOrder: %v", err)
		}
		requireSingleFastRequest(t, &requests, elapsed)

		if resp.Symbol != "BTCUSDT" || resp.OrderID != 28 || resp.OrderListID != -1 ||
			resp.Price != "1.00000000" || resp.ExecutedQty != "10.00000000" ||
			resp.WorkingTime != 1507725176595 || resp.SelfTradePreventionMode != "EXPIRE_MAKER" ||
			len(resp.Fills) != 1 || resp.Fills[0].TradeID != 56 {
			t.Fatalf("existing NewOrderResponse fields not preserved: %+v", resp)
		}

		body := marshalJSONMap(t, resp)
		requireJSONValue(t, body, "symbol", "BTCUSDT")
		requireJSONValue(t, body, "orderId", "28")
		requireJSONValue(t, body, "status", "FILLED")
		requireJSONValue(t, body, "workingTime", "1507725176595")
		requireJSONValue(t, body, "selfTradePreventionMode", "EXPIRE_MAKER")
		items := requirePreventedMatchesItems(t, body)
		if len(items) != 2 {
			t.Fatalf("len(preventedMatches) = %d, want 2", len(items))
		}
		requirePreventedMatchItems(t, items)
	})

	t.Run("GetOrder multiple items", func(t *testing.T) {
		var requests atomic.Int64
		srv := newJSONStub(t, http.MethodGet, "/api/v3/order", orderBodyWithPreventedMatches, &requests)
		client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))

		start := time.Now()
		order, err := client.GetOrder(context.Background(), &binance.GetOrderRequest{Symbol: "BTCUSDT", OrderID: 5})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("GetOrder: %v", err)
		}
		requireSingleFastRequest(t, &requests, elapsed)

		if order.Symbol != "BTCUSDT" || order.OrderID != 5 || order.OrderListID != 7 ||
			order.OrigClientOrderID != "orig-1" || order.Status != binance.OrderStatusExpiredInMatch ||
			order.Time != 1670217957498 || order.UpdateTime != 1670217957499 || order.IsWorking ||
			order.PreventedMatchID != 2 || order.PreventedQuantity != "1.50000000" ||
			order.ExpiryReason != "INSUFFICIENT_LIQUIDITY" {
			t.Fatalf("existing Order fields not preserved: %+v", order)
		}

		body := marshalJSONMap(t, order)
		requireJSONValue(t, body, "symbol", "BTCUSDT")
		requireJSONValue(t, body, "orderId", "5")
		requireJSONValue(t, body, "status", "EXPIRED_IN_MATCH")
		requireJSONValue(t, body, "preventedMatchId", "2")
		requireJSONValue(t, body, "preventedQuantity", "1.50000000")
		requireJSONValue(t, body, "expiryReason", "INSUFFICIENT_LIQUIDITY")
		items := requirePreventedMatchesItems(t, body)
		if len(items) != 2 {
			t.Fatalf("len(preventedMatches) = %d, want 2", len(items))
		}
		requirePreventedMatchItems(t, items)
	})

	t.Run("empty and missing preventedMatches", func(t *testing.T) {
		cases := []struct {
			name      string
			method    string
			path      string
			body      string
			wantItems int
			wantNull  bool
			orderID   string
			status    string
			call      func(context.Context, *binance.Client) (any, error)
		}{
			{
				name: "NewOrder empty array", method: http.MethodPost, path: "/api/v3/order",
				body: newOrderBaseJSON + `,"preventedMatches":[]}`, wantItems: 0, orderID: "28", status: "FILLED",
				call: func(ctx context.Context, c *binance.Client) (any, error) {
					return c.NewOrder(ctx, &binance.NewOrderRequest{
						Symbol: "BTCUSDT", Side: binance.SideSell, Type: binance.OrderTypeLimit,
						TimeInForce: binance.TimeInForceGTC, Quantity: "10", Price: "1",
					})
				},
			},
			{
				name: "NewOrder missing field", method: http.MethodPost, path: "/api/v3/order",
				body: newOrderBaseJSON + `}`, wantNull: true, orderID: "28", status: "FILLED",
				call: func(ctx context.Context, c *binance.Client) (any, error) {
					return c.NewOrder(ctx, &binance.NewOrderRequest{
						Symbol: "BTCUSDT", Side: binance.SideSell, Type: binance.OrderTypeLimit,
						TimeInForce: binance.TimeInForceGTC, Quantity: "10", Price: "1",
					})
				},
			},
			{
				name: "GetOrder empty array", method: http.MethodGet, path: "/api/v3/order",
				body: orderBaseJSON + `,"preventedMatches":[]}`, wantItems: 0, orderID: "5", status: "EXPIRED_IN_MATCH",
				call: func(ctx context.Context, c *binance.Client) (any, error) {
					return c.GetOrder(ctx, &binance.GetOrderRequest{Symbol: "BTCUSDT", OrderID: 5})
				},
			},
			{
				name: "GetOrder missing field", method: http.MethodGet, path: "/api/v3/order",
				body: orderBaseJSON + `}`, wantNull: true, orderID: "5", status: "EXPIRED_IN_MATCH",
				call: func(ctx context.Context, c *binance.Client) (any, error) {
					return c.GetOrder(ctx, &binance.GetOrderRequest{Symbol: "BTCUSDT", OrderID: 5})
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var requests atomic.Int64
				srv := newJSONStub(t, tc.method, tc.path, tc.body, &requests)
				client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))

				start := time.Now()
				resp, err := tc.call(context.Background(), client)
				elapsed := time.Since(start)
				if err != nil {
					t.Fatalf("call: %v", err)
				}
				requireSingleFastRequest(t, &requests, elapsed)

				body := marshalJSONMap(t, resp)
				requireJSONValue(t, body, "symbol", "BTCUSDT")
				requireJSONValue(t, body, "orderId", tc.orderID)
				requireJSONValue(t, body, "status", tc.status)
				raw, ok := body["preventedMatches"]
				if !ok {
					t.Fatalf("marshaled response missing preventedMatches: %v", body)
				}
				if tc.wantNull {
					if raw != nil {
						t.Fatalf("preventedMatches = %#v, want null for missing field", raw)
					}
					return
				}
				items, ok := raw.([]any)
				if !ok || len(items) != tc.wantItems {
					t.Fatalf("preventedMatches = %#v, want %d items", raw, tc.wantItems)
				}
			})
		}
	})
}

func TestListSymbolRulesMarketLotSize(t *testing.T) {
	t.Run("struct shape", func(t *testing.T) {
		rt := reflect.TypeOf(binance.SymbolRules{})
		requireJSONField(t, rt, "MarketStepSize", "marketStepSize", reflect.String)
		requireJSONField(t, rt, "MarketMinQty", "marketMinQty", reflect.String)
		requireJSONField(t, rt, "MarketMaxQty", "marketMaxQty", reflect.String)
	})

	t.Run("present and missing filters", func(t *testing.T) {
		var requests atomic.Int64
		srv := newJSONStub(t, http.MethodGet, "/api/v3/exchangeInfo", exchangeInfoWithMarketLotSize, &requests)
		client := binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(srv.URL))

		start := time.Now()
		rules, err := client.ListSymbolRules(context.Background(), []string{"BTCUSDT", "ETHUSDT"})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("ListSymbolRules: %v", err)
		}
		requireSingleFastRequest(t, &requests, elapsed)
		if len(rules) != 2 {
			t.Fatalf("len(rules) = %d, want 2", len(rules))
		}

		btc := marshalJSONMap(t, rules[0])
		requireJSONValue(t, btc, "symbol", "BTCUSDT")
		requireJSONValue(t, btc, "status", "TRADING")
		requireJSONValue(t, btc, "tickSize", "0.01000000")
		requireJSONValue(t, btc, "stepSize", "0.00001000")
		requireJSONValue(t, btc, "minQty", "0.00001000")
		requireJSONValue(t, btc, "maxQty", "9000.00000000")
		requireJSONValue(t, btc, "minNotional", "5.00000000")
		requireJSONValue(t, btc, "marketStepSize", "0.00100000")
		requireJSONValue(t, btc, "marketMinQty", "0.00100000")
		requireJSONValue(t, btc, "marketMaxQty", "100000.00000000")

		eth := marshalJSONMap(t, rules[1])
		requireJSONValue(t, eth, "symbol", "ETHUSDT")
		requireJSONValue(t, eth, "stepSize", "0.00010000")
		requireJSONValue(t, eth, "minQty", "0.00010000")
		requireJSONValue(t, eth, "maxQty", "100000.00000000")
		requireJSONValue(t, eth, "minNotional", "5.00000000")
		requireJSONValue(t, eth, "marketStepSize", "")
		requireJSONValue(t, eth, "marketMinQty", "")
		requireJSONValue(t, eth, "marketMaxQty", "")
	})
}

func newJSONStub(t *testing.T, method, path, body string, requests *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("unexpected request: %s %s, want %s %s", r.Method, r.URL.Path, method, path)
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func requireSingleFastRequest(t *testing.T, requests *atomic.Int64, elapsed time.Duration) {
	t.Helper()
	if got := requests.Load(); got != 1 {
		t.Errorf("requests = %d, want 1 (no extra requests)", got)
	}
	if elapsed > 2*time.Second {
		t.Errorf("elapsed = %v, want < 2s (no extra waits)", elapsed)
	}
}

func marshalJSONMap(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode marshaled JSON %s: %v", data, err)
	}
	return out
}

func requirePreventedMatchesField(t *testing.T, typ reflect.Type, typeName string) reflect.Type {
	t.Helper()
	field := requireJSONField(t, typ, "PreventedMatches", "preventedMatches", reflect.Slice)
	elem := field.Type.Elem()
	if elem.Kind() != reflect.Struct || elem.Name() != "PreventedMatch" {
		t.Fatalf("%s.PreventedMatches element type = %v, want []PreventedMatch", typeName, field.Type)
	}
	return elem
}

func requireJSONField(t *testing.T, typ reflect.Type, name, jsonTag string, wantKind reflect.Kind) reflect.StructField {
	t.Helper()
	field, ok := typ.FieldByName(name)
	if !ok {
		t.Fatalf("%s missing field %s", typ.Name(), name)
	}
	if got := field.Tag.Get("json"); got != jsonTag {
		t.Fatalf("%s.%s json tag = %q, want %q", typ.Name(), name, got, jsonTag)
	}
	if field.Type.Kind() != wantKind {
		t.Fatalf("%s.%s type = %s (kind %s), want kind %s", typ.Name(), name, field.Type, field.Type.Kind(), wantKind)
	}
	return field
}

func requirePreventedMatchesItems(t *testing.T, body map[string]any) []any {
	t.Helper()
	raw, ok := body["preventedMatches"]
	if !ok {
		t.Fatalf("marshaled response missing preventedMatches: %v", body)
	}
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("preventedMatches = %T (%v), want array", raw, raw)
	}
	return items
}

func requirePreventedMatchItems(t *testing.T, items []any) {
	t.Helper()
	want := []map[string]string{
		{
			"symbol":                           "BTCUSDT",
			"preventedMatchId":                 "0",
			"takerOrderId":                     "5",
			"makerSymbol":                      "BTCUSDT",
			"makerOrderId":                     "2",
			"tradeGroupId":                     "1",
			"selfTradePreventionMode":          "EXPIRE_MAKER",
			"price":                            "1.20000000",
			"takerPreventedQuantity":           "0.50000000",
			"makerPreventedQuantity":           "1.20000000",
			"effectiveSelfTradePreventionMode": "DECREMENT",
			"transactTime":                     "1669101687094",
		},
		{
			"symbol":                           "BTCUSDT",
			"preventedMatchId":                 "1",
			"takerOrderId":                     "5",
			"makerSymbol":                      "BTCUSDT",
			"makerOrderId":                     "3",
			"tradeGroupId":                     "-1",
			"selfTradePreventionMode":          "EXPIRE_BOTH",
			"price":                            "1.10000000",
			"takerPreventedQuantity":           "0.70000000",
			"makerPreventedQuantity":           "1.30000000",
			"effectiveSelfTradePreventionMode": "EXPIRE_BOTH",
			"transactTime":                     "1669101687095",
		},
	}
	for i, wantItem := range want {
		item, ok := items[i].(map[string]any)
		if !ok {
			t.Fatalf("preventedMatches[%d] = %T (%v), want object", i, items[i], items[i])
		}
		for key, wantVal := range wantItem {
			requireJSONValue(t, item, key, wantVal)
		}
	}
}

func requireJSONValue(t *testing.T, m map[string]any, key, want string) {
	t.Helper()
	raw, ok := m[key]
	if !ok {
		t.Errorf("missing JSON key %q in %v", key, m)
		return
	}
	var got string
	switch v := raw.(type) {
	case string:
		got = v
	case json.Number:
		got = v.String()
	default:
		t.Errorf("JSON key %q type = %T (%v), want string or number", key, raw, raw)
		return
	}
	if got != want {
		t.Errorf("JSON key %q = %q, want %q", key, got, want)
	}
}
