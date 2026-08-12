package upbit

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/golang-jwt/jwt/v5"
)

// roundTripFunc는 테스트용 RoundTripper 스텁입니다. 실제 HTTP 전송 없이
// 요청을 기록하고 canned 응답을 반환합니다. (pkg/common/client_test.go와 동일한 패턴)
type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func newResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// newTestClient는 실제 signer/decodeError를 장착한 Client를 만들고
// HttpClient만 스텁 transport로 교체합니다.
func newTestClient(t *testing.T, fn roundTripFunc) *Client {
	t.Helper()
	c := NewClient("test-access-key", "test-secret-key")
	c.HttpClient = newHTTPClient(fn)
	return c
}

func TestListCandlesDays_PublicGET_QueryParams_Decodes(t *testing.T) {
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `[{"market":"KRW-BTC","candle_date_time_utc":"2023-01-01T00:00:00","candle_date_time_kst":"2023-01-01T09:00:00","opening_price":100.0,"high_price":110.0,"low_price":90.0,"trade_price":105.5,"timestamp":1672531200000,"candle_acc_trade_price":1000000.0,"candle_acc_trade_volume":10000.0,"prev_closing_price":99.0,"change_price":6.5,"change_rate":0.06565656565656566,"converted_trade_price":105000.0}]`), nil
	})

	candles, err := c.ListCandlesDays(context.Background(), &ListCandlesDaysRequest{
		Market:              "KRW-BTC",
		Count:               2,
		ConvertingPriceUnit: "KRW",
	})
	if err != nil {
		t.Fatalf("ListCandlesDays returned error: %v", err)
	}
	if len(candles) != 1 {
		t.Fatalf("expected 1 candle, got %d", len(candles))
	}
	if candles[0].Market != "KRW-BTC" || candles[0].TradePrice != 105.5 || candles[0].Timestamp != 1672531200000 {
		t.Fatalf("decoded candle mismatch: %+v", candles[0])
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodGet {
		t.Fatalf("method mismatch: got=%s", captured.Method)
	}
	if captured.URL.Path != "/v1/candles/days" {
		t.Fatalf("path mismatch: got=%s", captured.URL.Path)
	}
	if captured.Header.Get("Accept") != "application/json" {
		t.Fatalf("accept mismatch: got=%q", captured.Header.Get("Accept"))
	}
	q := captured.URL.Query()
	if q.Get("market") != "KRW-BTC" || q.Get("count") != "2" || q.Get("converting_price_unit") != "KRW" {
		t.Fatalf("query params mismatch: got=%v", q)
	}
	if captured.Header.Get("Authorization") != "" {
		t.Fatal("public request must not carry Authorization header")
	}
}

func TestGetAccounts_AuthGET_AuthorizationHeader_Decodes(t *testing.T) {
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `[{"currency":"KRW","balance":"1000000.0","locked":"0.0","avg_buy_price":"0","avg_buy_price_modified":false,"unit_currency":"KRW"}]`), nil
	})

	accounts, err := c.GetAccounts(context.Background())
	if err != nil {
		t.Fatalf("GetAccounts returned error: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}
	if accounts[0].Currency != "KRW" || accounts[0].Balance != "1000000.0" {
		t.Fatalf("decoded account mismatch: %+v", accounts[0])
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodGet || captured.URL.Path != "/v1/accounts" {
		t.Fatalf("request mismatch: %s %s", captured.Method, captured.URL.Path)
	}
	authHeader := captured.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") || len(authHeader) <= len("Bearer ") {
		t.Fatalf("expected JWT Authorization header, got=%q", authHeader)
	}
}

func TestNewOrder_BodyPOST_ValidJSONBody_WithAuth(t *testing.T) {
	var captured *http.Request
	var bodyBytes []byte
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		return newResponse(http.StatusOK, `{"market":"KRW-BTC","uuid":"order-uuid-1","side":"bid","ord_type":"limit","price":"50000.0","state":"wait","created_at":"2023-01-01T00:00:00","volume":"0.001","remaining_volume":"0.001","executed_volume":"0.0","reserved_fee":"0.0","remaining_fee":"0.0","paid_fee":"0.0","locked":"0.0","trades_count":0}`), nil
	})

	order, err := c.NewOrder(context.Background(), &NewOrderRequest{
		Market:  "KRW-BTC",
		Side:    "bid",
		OrdType: "limit",
		Volume:  "0.001",
		Price:   "50000.0",
	})
	if err != nil {
		t.Fatalf("NewOrder returned error: %v", err)
	}
	if order.Uuid != "order-uuid-1" || order.State != "wait" {
		t.Fatalf("decoded order mismatch: %+v", order)
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodPost {
		t.Fatalf("method mismatch: got=%s", captured.Method)
	}
	if captured.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("content-type mismatch: got=%q", captured.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(captured.Header.Get("Authorization"), "Bearer ") {
		t.Fatalf("expected Authorization header, got=%q", captured.Header.Get("Authorization"))
	}
	if !json.Valid(bodyBytes) {
		t.Fatalf("body is not valid JSON: %s", bodyBytes)
	}
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	for key, want := range map[string]any{
		"market":   "KRW-BTC",
		"side":     "bid",
		"ord_type": "limit",
		"volume":   "0.001",
		"price":    "50000.0",
	} {
		if got := body[key]; got != want {
			t.Fatalf("body field %q = %v, want %v (body=%s)", key, got, want, bodyBytes)
		}
	}
}

// TestSigner_QueryHash_UsesRawNonEncodedQuery: B-15 수정 검증.
// 공백이 포함된 쿼리 값에서도 signer의 query_hash는 URL 인코딩 전 RAW 쿼리
// 문자열의 sha512 여야 하며, url-encoded 형태의 sha512와 달라야 합니다.
func TestSigner_QueryHash_UsesRawNonEncodedQuery(t *testing.T) {
	params := map[string]any{
		"market": "KRW-BTC",
		"q":      "a b", // 공백 포함 값 → 인코딩 전후 쿼리 문자열이 달라짐
	}
	keys := common.SortKeys(params)
	rawQuery := common.BuildQueryParamsRaw(keys, params)  // "market=KRW-BTC&q=a b"
	encodedQuery := common.BuildQueryParams(keys, params) // "market=KRW-BTC&q=a%20b"

	rawHash := sha512.Sum512([]byte(rawQuery))
	encodedHash := sha512.Sum512([]byte(encodedQuery))

	var authHeader string
	var transportQuery string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		authHeader = req.Header.Get("Authorization")
		transportQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", params, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	if authHeader == "" {
		t.Fatal("expected Authorization header")
	}
	token, err := jwt.Parse(strings.TrimPrefix(authHeader, "Bearer "), func(t *jwt.Token) (any, error) {
		return []byte("test-secret-key"), nil
	})
	if err != nil {
		t.Fatalf("parse JWT: %v", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type: %T", token.Claims)
	}
	queryHash, _ := claims["query_hash"].(string)
	if queryHash == "" {
		t.Fatal("expected query_hash claim in JWT payload")
	}
	if queryHash != hex.EncodeToString(rawHash[:]) {
		t.Fatalf("query_hash = %s, want sha512 of raw query %q = %s", queryHash, rawQuery, hex.EncodeToString(rawHash[:]))
	}
	if queryHash == hex.EncodeToString(encodedHash[:]) {
		t.Fatalf("query_hash must NOT be sha512 of the url-encoded query %q", encodedQuery)
	}
	if transportQuery != encodedQuery {
		t.Fatalf("transport query = %q, want url-encoded %q", transportQuery, encodedQuery)
	}
}

// TestGetDepositChance_MinimumDepositAmount_String_Decodes: A-1 모델 수정 검증.
// Upbit API가 minimum_deposit_amount를 JSON 문자열로 반환해도
// string 필드로 에러 없이 디코딩되어야 합니다.
func TestGetDepositChance_MinimumDepositAmount_String_Decodes(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"currency":"BTC","net_type":"MAINNET","is_deposit_possible":true,"deposit_impossible_reason":"","minimum_deposit_amount":"0.0005","minimum_deposit_confirmations":1,"decimal_precision":8}`), nil
	})

	resp, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{
		Currency: "BTC",
		NetType:  "MAINNET",
	})
	if err != nil {
		t.Fatalf("GetDepositChance returned error: %v", err)
	}
	if resp.Currency != "BTC" {
		t.Fatalf("currency mismatch: got=%q", resp.Currency)
	}
	if resp.MinimumDepositAmount != "0.0005" {
		t.Fatalf("minimum_deposit_amount = %q, want %q", resp.MinimumDepositAmount, "0.0005")
	}
	if !resp.IsDepositPossible || resp.MinimumDepositConfirmations != 1 || resp.DecimalPrecision != 8 {
		t.Fatalf("decoded response mismatch: %+v", resp)
	}
}

// TestGetDepositChance_MinimumDepositAmount_Number_Decodes: 라이브 검증 결과
// Upbit 가 minimum_deposit_amount 를 숫자로 반환함이 확인됨(공식 스키마는 string 이라 표기).
// FlexAmount 는 숫자 토큰도 문자열로 에러 없이 디코딩해야 한다.
func TestGetDepositChance_MinimumDepositAmount_Number_Decodes(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"currency":"BTC","net_type":"MAINNET","is_deposit_possible":true,"deposit_impossible_reason":"","minimum_deposit_amount":0.0005,"minimum_deposit_confirmations":1,"decimal_precision":8}`), nil
	})

	resp, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{
		Currency: "BTC",
		NetType:  "MAINNET",
	})
	if err != nil {
		t.Fatalf("GetDepositChance returned error: %v", err)
	}
	if resp.MinimumDepositAmount != "0.0005" {
		t.Fatalf("minimum_deposit_amount = %q, want %q", resp.MinimumDepositAmount, "0.0005")
	}
}

// TestListDeposits_MultipleUuids_RepeatedArrayKeys: B-16 배열 키 수정 검증.
// 여러 uuid는 uuids[0]=... 형태가 아니라 uuids[]=... 키가 반복된 형태로 전송됩니다.
func TestListDeposits_MultipleUuids_RepeatedArrayKeys(t *testing.T) {
	var rawQuery string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `[{"type":"deposit","uuid":"dep-1","currency":"BTC","net_type":"MAINNET","txid":"tx-1","state":"ACCEPTED","created_at":"2023-01-01T00:00:00","done_at":"","amount":"0.1","fee":"0.0","transaction_type":"default"}]`), nil
	})

	deposits, err := c.ListDeposits(context.Background(), &ListDepositsRequest{
		Uuids: []string{"uuid-1", "uuid-2"},
	})
	if err != nil {
		t.Fatalf("ListDeposits returned error: %v", err)
	}
	if len(deposits) != 1 || deposits[0].Uuid != "dep-1" {
		t.Fatalf("decoded deposits mismatch: %+v", deposits)
	}
	if got := strings.Count(rawQuery, "uuids[]="); got != 2 {
		t.Fatalf("expected 2 repeated uuids[]= keys, got %d (raw=%q)", got, rawQuery)
	}
	if !strings.Contains(rawQuery, "uuids[]=uuid-1") || !strings.Contains(rawQuery, "uuids[]=uuid-2") {
		t.Fatalf("missing uuids values in raw query: %q", rawQuery)
	}
	if strings.Contains(rawQuery, "uuids[0]") {
		t.Fatalf("must not use indexed uuids[0] keys, got raw=%q", rawQuery)
	}
}

func TestErrorDecoding_UpbitErrorJSON_ReturnsErrorWithMessage(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusUnauthorized, `{"error":{"message":"잘못된 요청입니다","name":"invalid_query"}}`), nil
	})

	_, err := c.GetAccounts(context.Background())
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
	var apiErr ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected ErrorResponse, got %T: %v", err, err)
	}
	if apiErr.ErrorInfo.Message != "잘못된 요청입니다" || apiErr.ErrorInfo.Name != "invalid_query" {
		t.Fatalf("decoded error mismatch: %+v", apiErr)
	}
	if !strings.Contains(err.Error(), "잘못된 요청입니다") || !strings.Contains(err.Error(), "invalid_query") {
		t.Fatalf("error message should carry message and code: %v", err)
	}
}

// TestNilRequest_ReturnsError_NoPanic: B-20 nil 요청 가드 검증.
// nil *Request를 전달하면 패닉 없이 에러를 반환해야 합니다.
func TestNilRequest_ReturnsError_NoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("nil request caused panic: %v", r)
		}
	}()

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		t.Fatal("transport must not be called for nil request")
		return nil, nil
	})

	ctx := context.Background()

	if _, err := c.GetDepositChance(ctx, nil); err == nil {
		t.Fatal("GetDepositChance(nil) must return error")
	}
	if _, err := c.ListDeposits(ctx, nil); err == nil {
		t.Fatal("ListDeposits(nil) must return error")
	}
	if _, err := c.NewOrder(ctx, nil); err == nil {
		t.Fatal("NewOrder(nil) must return error")
	}
	if _, err := c.ListCandlesDays(ctx, nil); err == nil {
		t.Fatal("ListCandlesDays(nil) must return error")
	}
}
