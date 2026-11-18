package binance

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newFuturesTestClient 는 실제 signer/decodeError 를 장착하고 HttpClient 만 스텁으로 교체합니다.
func newFuturesTestClient(t *testing.T, fn roundTripFunc) *FuturesClient {
	t.Helper()

	c := NewFuturesClient(docAPIKey, docSecretKey)
	c.HttpClient = newHTTPClient(fn)
	return c
}

// TestGetFuturesExchangeInfo_DecodesSymbolsAndFilters 는 fapi 응답이
// 스팟과 다른 필드(pair/contractType/marginAsset)와 필터(MIN_NOTIONAL/PERCENT_PRICE)를
// 그대로 디코딩하고 /fapi/v1/exchangeInfo 로 요청하는지 확인합니다.
func TestGetFuturesExchangeInfo_DecodesSymbolsAndFilters(t *testing.T) {
	const body = `{
		"timezone": "UTC",
		"serverTime": 1794985211303,
		"futuresType": "U_MARGINED",
		"rateLimits": [{"rateLimitType": "REQUEST_WEIGHT", "interval": "MINUTE", "intervalNum": 1, "limit": 2400}],
		"exchangeFilters": [],
		"assets": [{"asset": "USDT", "marginAvailable": true, "autoAssetExchange": "-10000"}],
		"symbols": [{
			"symbol": "BTCUSDT",
			"pair": "BTCUSDT",
			"contractType": "PERPETUAL",
			"deliveryDate": 4133404800000,
			"onboardDate": 1567965300000,
			"status": "TRADING",
			"baseAsset": "BTC",
			"quoteAsset": "USDT",
			"marginAsset": "USDT",
			"pricePrecision": 2,
			"quantityPrecision": 3,
			"baseAssetPrecision": 8,
			"quotePrecision": 8,
			"underlyingType": "COIN",
			"underlyingSubType": ["PoW", "Crypto"],
			"triggerProtect": "0.0300",
			"liquidationFee": "0.012500",
			"marketTakeBound": "0.03",
			"orderTypes": ["LIMIT", "MARKET"],
			"timeInForce": ["GTC", "IOC", "FOK", "GTX", "GTD"],
			"filters": [
				{"filterType": "PRICE_FILTER", "tickSize": "0.10", "minPrice": "556.80", "maxPrice": "4529764"},
				{"filterType": "LOT_SIZE", "stepSize": "0.001", "minQty": "0.001", "maxQty": "1000"},
				{"filterType": "MARKET_LOT_SIZE", "stepSize": "0.001", "minQty": "0.001", "maxQty": "120"},
				{"filterType": "MAX_NUM_ORDERS", "limit": 200},
				{"filterType": "MIN_NOTIONAL", "notional": "50"},
				{"filterType": "PERCENT_PRICE", "multiplierDown": "0.9700", "multiplierUp": "1.0300", "multiplierDecimal": "4"}
			]
		}]
	}`

	var gotPath string
	var gotQuery string
	c := newFuturesTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, body), nil
	})

	info, err := c.GetExchangeInfo(context.Background())
	if err != nil {
		t.Fatalf("GetExchangeInfo: %v", err)
	}

	if gotPath != "/fapi/v1/exchangeInfo" {
		t.Fatalf("path = %q, want /fapi/v1/exchangeInfo", gotPath)
	}
	if gotQuery != "" {
		t.Fatalf("query = %q, fapi exchangeInfo 는 파라미터 없이 호출해야 합니다", gotQuery)
	}
	if info.FuturesType != "U_MARGINED" || info.ServerTime != 1794985211303 {
		t.Fatalf("header fields = %+v", info)
	}
	if len(info.Assets) != 1 || info.Assets[0].Asset != "USDT" || !info.Assets[0].MarginAvailable {
		t.Fatalf("assets = %+v", info.Assets)
	}
	if len(info.Symbols) != 1 {
		t.Fatalf("len(symbols) = %d, want 1", len(info.Symbols))
	}

	sym := info.Symbols[0]
	if sym.Symbol != "BTCUSDT" || sym.Pair != "BTCUSDT" || sym.ContractType != ContractTypePerpetual {
		t.Fatalf("symbol fields = %+v", sym)
	}
	if sym.MarginAsset != "USDT" || sym.OnboardDate != 1567965300000 {
		t.Fatalf("margin/onboard = %+v", sym)
	}
	if !sym.IsPerpetual() {
		t.Fatal("PERPETUAL 은 무기한으로 분류돼야 합니다")
	}

	wantFilters := []FuturesFilter{
		{FilterType: "PRICE_FILTER", TickSize: "0.10", MinPrice: "556.80", MaxPrice: "4529764"},
		{FilterType: "LOT_SIZE", StepSize: "0.001", MinQty: "0.001", MaxQty: "1000"},
		{FilterType: "MARKET_LOT_SIZE", StepSize: "0.001", MinQty: "0.001", MaxQty: "120"},
		{FilterType: "MAX_NUM_ORDERS", Limit: 200},
		{FilterType: "MIN_NOTIONAL", Notional: "50"},
		{FilterType: "PERCENT_PRICE", MultiplierDown: "0.9700", MultiplierUp: "1.0300", MultiplierDecimal: "4"},
	}
	if len(sym.Filters) != len(wantFilters) {
		t.Fatalf("len(filters) = %d, want %d", len(sym.Filters), len(wantFilters))
	}
	for i := range wantFilters {
		if sym.Filters[i] != wantFilters[i] {
			t.Fatalf("filters[%d] = %+v\nwant %+v", i, sym.Filters[i], wantFilters[i])
		}
	}
}

// TestListPerpetuals_ExcludesQuarterly 은 무기한 계열만 남기고 분기물을 제외하는지 확인합니다.
func TestListPerpetuals_ExcludesQuarterly(t *testing.T) {
	const body = `{
		"symbols": [
			{"symbol": "BTCUSDT", "contractType": "PERPETUAL", "status": "TRADING"},
			{"symbol": "BTCUSDT_260327", "contractType": "CURRENT_QUARTER", "status": "TRADING"},
			{"symbol": "BTCUSDT_260626", "contractType": "NEXT_QUARTER", "status": "TRADING"},
			{"symbol": "ETHUSDT", "contractType": "PERPETUAL", "status": "SETTLING"},
			{"symbol": "AAPLUSDT", "contractType": "TRADIFI_PERPETUAL", "status": "TRADING"}
		]
	}`

	c := newFuturesTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, body), nil
	})

	symbols, err := c.ListPerpetuals(context.Background())
	if err != nil {
		t.Fatalf("ListPerpetuals: %v", err)
	}

	got := make([]string, len(symbols))
	for i, s := range symbols {
		got[i] = s.Symbol
	}
	if want := "BTCUSDT,ETHUSDT,AAPLUSDT"; strings.Join(got, ",") != want {
		t.Fatalf("symbols = %v, want %s", got, want)
	}
}

// TestFuturesSyncTime_AlignsSignedTimestamp 은 /fapi/v1/time 의 서버 시각으로
// 이후 서명 요청의 timestamp 가 보정되는지 확인합니다.
func TestFuturesSyncTime_AlignsSignedTimestamp(t *testing.T) {
	localNow := time.UnixMilli(docTimestamp)
	const offset = 60_000 // 서버가 1분 앞서 있음

	var gotPaths []string
	var signedQuery string
	c := newFuturesTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotPaths = append(gotPaths, req.URL.Path)
		switch req.URL.Path {
		case "/fapi/v1/time":
			return newResponse(http.StatusOK, `{"serverTime":`+strconv.FormatInt(docTimestamp+offset, 10)+`}`), nil
		default:
			signedQuery = req.URL.RawQuery
			return newResponse(http.StatusOK, `{"ok":true}`), nil
		}
	})
	c.sg.now = func() time.Time { return localNow }

	serverTime, err := c.SyncTime(context.Background())
	if err != nil {
		t.Fatalf("SyncTime: %v", err)
	}
	if serverTime != docTimestamp+offset {
		t.Fatalf("serverTime = %d, want %d", serverTime, docTimestamp+offset)
	}

	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/fapi/v1/openOrders", nil, &struct{}{}); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}
	if strings.Join(gotPaths, ",") != "/fapi/v1/time,/fapi/v1/openOrders" {
		t.Fatalf("paths = %v", gotPaths)
	}
	if want := "timestamp=" + strconv.FormatInt(docTimestamp+offset, 10); !strings.Contains(signedQuery, want) {
		t.Fatalf("signed query = %q, want %s", signedQuery, want)
	}
}

// TestNewFuturesClient_EndpointOptions 는 기본 엔드포인트와 테스트넷 전환,
// 후행 슬래시 제거를 고정합니다.
func TestNewFuturesClient_EndpointOptions(t *testing.T) {
	if got := NewFuturesClient("", "").BaseUrl; got != DefaultFuturesBaseURL {
		t.Fatalf("default BaseUrl = %q, want %q", got, DefaultFuturesBaseURL)
	}

	c := NewFuturesClient("", "", WithFuturesBaseURL(FuturesTestnetBaseURL+"/"))
	if c.BaseUrl != FuturesTestnetBaseURL {
		t.Fatalf("BaseUrl = %q, want %q", c.BaseUrl, FuturesTestnetBaseURL)
	}
}
