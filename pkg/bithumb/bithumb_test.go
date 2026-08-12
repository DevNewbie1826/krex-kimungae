package bithumb

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/goccy/go-json"
)

// roundTripFunc는 테스트용 스텁 RoundTripper입니다.
// pkg/common/client_test.go의 동일한 헬퍼 패턴을 재사용합니다.
type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// newStubClient는 스텁 전송 계층을 장착한 Bithumb 클라이언트를 생성합니다.
// 실거래소 호출 없이 요청 캡처/고정 응답을 가능하게 합니다.
func newStubClient(fn roundTripFunc) *Client {
	c := NewClient("test-api-key", "test-secret-key")
	c.BaseClient.HttpClient = &http.Client{Transport: fn}
	return c
}

func newResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// decodeJWTClaims는 Bearer 토큰의 JWT 페이로드(클레임)를 디코딩합니다.
func decodeJWTClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("invalid JWT token: %q", token)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode JWT payload: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("unmarshal JWT claims: %v", err)
	}
	return claims
}

// verifyJWTSignature는 golang-jwt HS256 서명을 비밀키로 재계산해 검증합니다.
// Bithumb signer가 실제 서명을 생성했음을 결정적으로 확인합니다.
func verifyJWTSignature(t *testing.T, token, secret string) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("invalid JWT token: %q", token)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if parts[2] != expected {
		t.Fatalf("JWT signature mismatch: got=%q want=%q", parts[2], expected)
	}
}

// 1. Public GET 디코딩
func TestListMarketCodes_PublicGET_Decodes(t *testing.T) {
	var gotPath, gotMethod string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotMethod = req.Method
		return newResponse(http.StatusOK, `[
			{"market":"KRW-BTC","korean_name":"비트코인","english_name":"Bitcoin","market_warning":"NONE","is_trading_suspended":false},
			{"market":"KRW-ETH","korean_name":"이더리움","english_name":"Ethereum","market_warning":"NONE","is_trading_suspended":false}
		]`), nil
	})

	resp, err := client.ListMarketCodes(context.Background(), true)
	if err != nil {
		t.Fatalf("ListMarketCodes returned error: %v", err)
	}
	if gotPath != "/v1/market/all" {
		t.Errorf("path mismatch: got=%q", gotPath)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method mismatch: got=%q", gotMethod)
	}
	if len(resp) != 2 {
		t.Fatalf("decoded %d markets, want 2", len(resp))
	}
	if resp[0].Market != "KRW-BTC" || resp[0].KoreanName != "비트코인" || resp[0].EnglishName != "Bitcoin" {
		t.Errorf("decoded market mismatch: %+v", resp[0])
	}
	if resp[0].IsTradingSuspended || resp[0].MarketWarning != "NONE" {
		t.Errorf("decoded flags mismatch: %+v", resp[0])
	}
}

// 2. 인증 GET: Bithumb 서명 헤더(Authorization: Bearer JWT) + 디코딩
func TestGetAccounts_AuthenticatedGET_SignatureAndDecode(t *testing.T) {
	var authHeader string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		authHeader = req.Header.Get("Authorization")
		return newResponse(http.StatusOK, `[
			{"currency":"KRW","balance":"1000000.0","locked":"0.0","avg_buy_price":"0","avg_buy_price_modified":false,"unit_currency":"KRW"},
			{"currency":"BTC","balance":"0.5123","locked":"0.01","avg_buy_price":"42000000","avg_buy_price_modified":false,"unit_currency":"KRW"}
		]`), nil
	})

	resp, err := client.GetAccounts(context.Background())
	if err != nil {
		t.Fatalf("GetAccounts returned error: %v", err)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing Bithumb Authorization header: got=%q", authHeader)
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	verifyJWTSignature(t, token, "test-secret-key")
	claims := decodeJWTClaims(t, token)
	if claims["access_key"] != "test-api-key" {
		t.Errorf("JWT access_key mismatch: got=%v", claims["access_key"])
	}
	if _, ok := claims["nonce"]; !ok {
		t.Errorf("JWT nonce missing: %v", claims)
	}
	if _, ok := claims["timestamp"]; !ok {
		t.Errorf("JWT timestamp missing: %v", claims)
	}
	// GetAccounts는 쿼리 파라미터가 없으므로 query_hash가 없어야 합니다.
	if _, ok := claims["query_hash"]; ok {
		t.Errorf("unexpected query_hash for param-less auth GET: %v", claims)
	}
	if len(resp) != 2 {
		t.Fatalf("decoded %d accounts, want 2", len(resp))
	}
	if resp[0].Currency != "KRW" || resp[0].Balance != "1000000.0" {
		t.Errorf("decoded account mismatch: %+v", resp[0])
	}
	if resp[1].Currency != "BTC" || resp[1].Balance != "0.5123" || resp[1].AvgBuyPrice != "42000000" {
		t.Errorf("decoded BTC account mismatch: %+v", resp[1])
	}
}

// 3. Body POST: 캡처된 본문 JSON + 인증
func TestPlaceOrder_BodyPOST_CapturedBodyAndAuth(t *testing.T) {
	var capturedBody string
	var authHeader, contentType string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		capturedBody = string(b)
		authHeader = req.Header.Get("Authorization")
		contentType = req.Header.Get("Content-Type")
		return newResponse(http.StatusOK, `{"order_id":"ord-1","market":"KRW-BTC","side":"bid","order_type":"limit","created_at":"2024-01-15T00:00:00"}`), nil
	})

	resp, err := client.PlaceOrder(context.Background(), PlaceOrderRequest{
		Market:    "KRW-BTC",
		Side:      SideBid,
		Price:     "50000000",
		Volume:    "0.001",
		OrderType: OrderTypeLimit,
	})
	if err != nil {
		t.Fatalf("PlaceOrder returned error: %v", err)
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type mismatch: got=%q", contentType)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(capturedBody), &body); err != nil {
		t.Fatalf("captured body is not valid JSON: %v (body=%q)", err, capturedBody)
	}
	if body["market"] != "KRW-BTC" || body["side"] != "bid" || body["price"] != "50000000" ||
		body["volume"] != "0.001" || body["order_type"] != "limit" {
		t.Errorf("captured body fields mismatch: %v", body)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing auth header on POST: got=%q", authHeader)
	}
	verifyJWTSignature(t, strings.TrimPrefix(authHeader, "Bearer "), "test-secret-key")
	if resp.OrderId != "ord-1" || resp.Market != "KRW-BTC" {
		t.Errorf("decoded order response mismatch: %+v", resp)
	}
}

// 4. A-3/A-5 모델 수정: RecentTradesHistory의 분수 change_price + 큰 int64 timestamp/sequential_id
func TestRecentTradesHistory_ModelFix_DecodesFractionalAndInt64(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[
			{
				"market": "KRW-BTC",
				"trade_date_utc": "2024-01-15",
				"trade_time_utc": "10:30:00",
				"timestamp": 1705314600000,
				"trade_price": 52445000.5,
				"trade_volume": 0.0123,
				"prev_closing_price": 52000000.25,
				"change_price": 445000.75,
				"ask_bid": "ASK",
				"sequential_id": 1698375298475321
			}
		]`), nil
	})

	resp, err := client.RecentTradesHistory(context.Background(), RecentTradesHistoryRequest{
		Market: "KRW-BTC",
		Count:  1,
	})
	if err != nil {
		t.Fatalf("RecentTradesHistory returned error: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("decoded %d ticks, want 1", len(resp))
	}
	// ChangePrice(ChanePrice 오타 수정)가 분수값을 그대로 디코딩해야 합니다.
	if resp[0].ChangePrice != 445000.75 {
		t.Errorf("ChangePrice mismatch: got=%v want=445000.75", resp[0].ChangePrice)
	}
	if resp[0].TradePrice != 52445000.5 {
		t.Errorf("TradePrice mismatch: got=%v want=52445000.5", resp[0].TradePrice)
	}
	// 큰 값이 int64에 정확히 들어맞아야 합니다.
	if resp[0].Timestamp != int64(1705314600000) {
		t.Errorf("Timestamp mismatch: got=%d want=1705314600000", resp[0].Timestamp)
	}
	if resp[0].SequentialID != int64(1698375298475321) {
		t.Errorf("SequentialID mismatch: got=%d want=1698375298475321", resp[0].SequentialID)
	}
}

// 5. A-6/A-7 모델 수정: DailyCandles의 분수 trade_price + converted_trade_price
func TestDailyCandles_ModelFix_DecodesFractionalAndConvertedPrice(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[
			{
				"market": "KRW-BTC",
				"candle_date_time_utc": "2024-01-15T00:00:00",
				"candle_date_time_kst": "2024-01-15T09:00:00",
				"opening_price": 52000000.5,
				"high_price": 52500000.25,
				"low_price": 51800000.75,
				"trade_price": 52445000.5,
				"timestamp": 1705287600000,
				"candle_acc_trade_price": 123456789.5,
				"candle_acc_trade_volume": 2.3456,
				"prev_closing_price": 52000000.0,
				"change_price": 445000.5,
				"change_rate": 0.00856,
				"converted_trade_price": 52445000.5
			}
		]`), nil
	})

	resp, err := client.DailyCandles(context.Background(), DailyCandlesRequest{
		Market:              "KRW-BTC",
		Count:               1,
		ConvertingPriceUnit: "KRW",
	})
	if err != nil {
		t.Fatalf("DailyCandles returned error: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("decoded %d candles, want 1", len(resp))
	}
	if resp[0].TradePrice != 52445000.5 {
		t.Errorf("TradePrice mismatch: got=%v want=52445000.5", resp[0].TradePrice)
	}
	if resp[0].ConvertedTradePrice != 52445000.5 {
		t.Errorf("ConvertedTradePrice mismatch: got=%v want=52445000.5", resp[0].ConvertedTradePrice)
	}
	if resp[0].OpeningPrice != 52000000.5 || resp[0].HighPrice != 52500000.25 || resp[0].LowPrice != 51800000.75 {
		t.Errorf("price fields mismatch: %+v", resp[0])
	}
	if resp[0].Timestamp != int64(1705287600000) {
		t.Errorf("Timestamp mismatch: got=%d want=1705287600000", resp[0].Timestamp)
	}
}

// 6. A-2 경로 수정: TWAP 주문은 /v1/twap으로 전송 (NOT /v2/twap)
func TestTwapOrderRequest_PathIsV1Twap(t *testing.T) {
	var gotPath, gotMethod string
	var authHeader string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotMethod = req.Method
		authHeader = req.Header.Get("Authorization")
		return newResponse(http.StatusOK, `{"algo_order_id":"twap-123"}`), nil
	})

	resp, err := client.TwapOrderRequest(context.Background(), TwapOrderRequest{
		Market:    "KRW-BTC",
		Side:      SideBid,
		Price:     "50000000",
		Volume:    "0.001",
		Duration:  "600",
		Frequency: "60",
	})
	if err != nil {
		t.Fatalf("TwapOrderRequest returned error: %v", err)
	}
	if gotPath != "/v1/twap" {
		t.Errorf("path mismatch: got=%q want=/v1/twap", gotPath)
	}
	if strings.Contains(gotPath, "/v2/twap") {
		t.Errorf("path must NOT be /v2/twap, got=%q", gotPath)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method mismatch: got=%q", gotMethod)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing auth header on TWAP POST: got=%q", authHeader)
	}
	verifyJWTSignature(t, strings.TrimPrefix(authHeader, "Bearer "), "test-secret-key")
	if resp == nil || resp.AlgoOrderID != "twap-123" {
		t.Errorf("decoded TWAP response mismatch: %+v", resp)
	}
}

// 7. A-8 파라미터 수정: ListTwapOrders OrderBy=asc -> 쿼리에 order_by=asc
func TestListTwapOrders_OrderByAsc_QueryHasOrderByAsc(t *testing.T) {
	var rawQuery, gotPath string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		gotPath = req.URL.Path
		return newResponse(http.StatusOK, `{
			"has_next": true,
			"next_key": "cursor-2",
			"orders": [
				{"uuid":"u1","side":"bid","price":"50000000","state":"wait","market":"KRW-BTC","created_at":"2024-01-15T00:00:00","volume":"0.001","finished_at":"","total_order_count":1,"total_trades_count":1,"progress_count":1,"total_executed_amount":"50000","total_executed_volume":"0.001","avg_trade_price":"50000000","canceled_at":"","cancel_type":""}
			]
		}`), nil
	})

	resp, err := client.ListTwapOrders(context.Background(), ListTwapOrdersRequest{
		Market:  "KRW-BTC",
		OrderBy: OrderByAsc,
	})
	if err != nil {
		t.Fatalf("ListTwapOrders returned error: %v", err)
	}
	if gotPath != "/v1/twap" {
		t.Errorf("path mismatch: got=%q want=/v1/twap", gotPath)
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		t.Fatalf("parse captured query %q: %v", rawQuery, err)
	}
	if got := q.Get("order_by"); got != "asc" {
		t.Errorf("order_by mismatch: got=%q want=asc (raw query=%q)", got, rawQuery)
	}
	if got := q.Get("market"); got != "KRW-BTC" {
		t.Errorf("market mismatch: got=%q (raw query=%q)", got, rawQuery)
	}
	if !resp.HasNext || resp.NextKey != "cursor-2" || len(resp.Data) != 1 {
		t.Fatalf("decoded response mismatch: %+v", resp)
	}
	if resp.Data[0].UUID != "u1" || resp.Data[0].State != OrderStateWait {
		t.Errorf("decoded order info mismatch: %+v", resp.Data[0])
	}
}

// 8. 에러 디코딩: Bithumb 표준 에러 JSON -> ErrorResponse 반환
func TestErrorDecoding_BithumbErrorJSON_ReturnsError(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusBadRequest, `{"error":{"message":"잘못된 요청입니다","name":"Bad Request"}}`), nil
	})

	_, err := client.ListMarketCodes(context.Background(), false)
	if err == nil {
		t.Fatal("expected error for 400 response, got nil")
	}
	var apiErr ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected ErrorResponse, got %T: %v", err, err)
	}
	if apiErr.ErrorInfo.Name != "Bad Request" || apiErr.ErrorInfo.Message != "잘못된 요청입니다" {
		t.Errorf("decoded error fields mismatch: %+v", apiErr.ErrorInfo)
	}
	if !strings.Contains(err.Error(), "API 에러") || !strings.Contains(err.Error(), "Bad Request") {
		t.Errorf("error string mismatch: %q", err.Error())
	}
}

// 9. B-20: pkg/bithumb에는 포인터 요청 파라미터가 없어(모든 요청이 값 전달) nil *Request가
// 발생할 수 없습니다. 값 시맨틱스로 인해 빈(제로값) 요청도 패닉 없이 안전하게 처리됨을 고정합니다.
func TestListTwapOrders_ZeroValueRequest_NoPanic(t *testing.T) {
	var rawQuery string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{"has_next":false,"next_key":"","orders":[]}`), nil
	})

	resp, err := client.ListTwapOrders(context.Background(), ListTwapOrdersRequest{})
	if err != nil {
		t.Fatalf("zero-value request returned error: %v", err)
	}
	if rawQuery != "" {
		t.Errorf("zero-value request must send no query params, got=%q", rawQuery)
	}
	if resp == nil || resp.HasNext || len(resp.Data) != 0 {
		t.Errorf("decoded response mismatch: %+v", resp)
	}
}
