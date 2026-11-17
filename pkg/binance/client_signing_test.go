package binance

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// roundTripFunc 는 테스트용 RoundTripper 스텁입니다. (pkg/upbit/upbit_test.go 와 동일 패턴)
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

// newTestClient 는 실제 signer/decodeError 를 장착하고 HttpClient 만 스텁으로 교체합니다.
// 타임스탬프를 고정해 서명 입력을 결정적으로 만듭니다.
func newTestClient(t *testing.T, fn roundTripFunc) *Client {
	t.Helper()

	c := NewClient(docAPIKey, docSecretKey)
	c.HttpClient = newHTTPClient(fn)
	c.sg.now = func() time.Time { return time.UnixMilli(docTimestamp) }
	c.sg.recvWindow = docRecvWindow
	return c
}

// Binance 공식 문서(SIGNED Endpoint Examples for POST /api/v3/order)의 예제 값입니다.
const (
	docAPIKey     = "vmPUZE6mv9SD5VNHk4HlWFsOr6aKE2zvsw0MuIgwCIPy6utIco14y7Ju91duEh8A"
	docSecretKey  = "NhqPtmdSJYdKjVHjA7PZj4Mge3R5YNiP1e3UZjInClVN65XAbvqqM6A7H5fATj0j"
	docTimestamp  = int64(1499827319559)
	docRecvWindow = int64(5000)

	// ASCII 전용 예제 payload (문서에 적힌 순서 그대로)
	docPayloadASCII = "symbol=LTCBTC&side=BUY&type=LIMIT&timeInForce=GTC&quantity=1&price=0.1&recvWindow=5000&timestamp=1499827319559"
	// 위 payload 의 HMAC-SHA256 hex (문서 기재값)
	docSignatureASCII = "c8db56825ae71d6d79447849e617115f4a920fa2acdcab2b053c4b2838bd6b71"

	// 비ASCII(전각 숫자) 예제: 심볼이 １２３４５６
	docPayloadUnicode = "symbol=%EF%BC%91%EF%BC%92%EF%BC%93%EF%BC%94%EF%BC%95%EF%BC%96&side=BUY&type=LIMIT&timeInForce=GTC&quantity=1&price=0.1&recvWindow=5000&timestamp=1499827319559"
	// 위 payload 의 HMAC-SHA256 hex (문서 기재값)
	docSignatureUnicode = "e1353ec6b14d888f1164ae9af8228a3dbd508bc82eb867db8ab6046442f33ef3"
)

// TestHMACSHA256_OfficialVector 는 Binance 문서의 서명 벡터와 일치하는지 확인합니다.
// 이 테스트가 통과하면 HMAC 입력 구성과 hex 인코딩이 문서와 동일합니다.
func TestHMACSHA256_OfficialVector(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    string
	}{
		{"ascii", docPayloadASCII, docSignatureASCII},
		{"unicode percent-encoded", docPayloadUnicode, docSignatureUnicode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hmacSHA256Hex(docSecretKey, tt.payload)
			if got != tt.want {
				t.Fatalf("signature = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestSigner_SignsExactlyTheTransmittedQuery 는 서명 대상이 실제 전송 쿼리와
// 문자 단위로 동일한지 확인합니다. 서버는 수신한 쿼리로 서명을 재계산하므로
// 이 불변식이 깨지면 모든 서명 요청이 -1022 로 거부됩니다.
func TestSigner_SignsExactlyTheTransmittedQuery(t *testing.T) {
	var gotQuery string
	var gotAPIKeyHeader string

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotQuery = req.URL.RawQuery
		gotAPIKeyHeader = req.Header.Get("X-MBX-APIKEY")
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/api/v3/account",
		map[string]any{"omitZeroBalances": true}, &out); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}

	if gotAPIKeyHeader != docAPIKey {
		t.Fatalf("X-MBX-APIKEY = %q, want %q", gotAPIKeyHeader, docAPIKey)
	}

	const marker = "&signature="
	idx := strings.LastIndex(gotQuery, marker)
	if idx < 0 {
		t.Fatalf("전송 쿼리에 signature 가 없습니다: %q", gotQuery)
	}

	signed := gotQuery[:idx]
	signature := gotQuery[idx+len(marker):]

	if want := hmacSHA256Hex(docSecretKey, signed); signature != want {
		t.Fatalf("signature = %s, want %s (signed=%q)", signature, want, signed)
	}

	for _, want := range []string{
		"omitZeroBalances=true",
		"recvWindow=5000",
		"timestamp=1499827319559",
	} {
		if !strings.Contains(signed, want) {
			t.Fatalf("서명 대상에 %q 가 없습니다: %q", want, signed)
		}
	}

	// signature 는 서명 대상에 포함되면 안 됩니다(서버 재계산 불가).
	if strings.Contains(signed, "signature=") {
		t.Fatalf("서명 대상에 signature 가 포함됐습니다: %q", signed)
	}
}

// TestSigner_UnicodeSymbolMatchesOfficialVector 는 전각 문자 심볼이 문서 예제와
// 같은 퍼센트 인코딩으로 전송되는지 확인합니다. (전송 쿼리 = 서명 입력)
func TestSigner_UnicodeSymbolMatchesOfficialVector(t *testing.T) {
	var gotQuery string

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{}`), nil
	})

	if err := c.DoQuery(context.Background(), http.MethodPost, true, "/api/v3/order", map[string]any{
		"symbol":      "１２３４５６",
		"side":        "BUY",
		"type":        "LIMIT",
		"timeInForce": "GTC",
		"quantity":    "1",
		"price":       "0.1",
	}, &struct{}{}); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}

	if !strings.Contains(gotQuery, "symbol=%EF%BC%91%EF%BC%92%EF%BC%93%EF%BC%94%EF%BC%95%EF%BC%96") {
		t.Fatalf("전각 심볼이 문서와 같은 인코딩이 아닙니다: %q", gotQuery)
	}
}

// TestNewOrder_ParamsGoInQueryNotBody 는 Binance 서명 규칙상 POST 파라미터가
// 쿼리로 전송되는지 확인합니다. (본문에 넣으면 서버가 서명을 검증할 수 없음)
func TestNewOrder_ParamsGoInQueryNotBody(t *testing.T) {
	var gotMethod string
	var gotQuery string
	var gotBody string

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotQuery = req.URL.RawQuery
		if req.Body != nil {
			raw, _ := io.ReadAll(req.Body)
			gotBody = string(raw)
		}
		return newResponse(http.StatusOK, `{"symbol":"BTCUSDT","orderId":28,"status":"NEW"}`), nil
	})

	res, err := c.NewOrder(context.Background(), &NewOrderRequest{
		Symbol:      "BTCUSDT",
		Side:        SideBuy,
		Type:        OrderTypeLimit,
		TimeInForce: TimeInForceGTC,
		Quantity:    "0.01",
		Price:       "50000",
	})
	if err != nil {
		t.Fatalf("NewOrder: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("method = %s, want POST", gotMethod)
	}
	if gotBody != "" {
		t.Fatalf("요청 본문이 비어 있어야 합니다, got %q", gotBody)
	}
	for _, want := range []string{"symbol=BTCUSDT", "side=BUY", "type=LIMIT", "timeInForce=GTC", "quantity=0.01", "price=50000"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("쿼리에 %q 가 없습니다: %q", want, gotQuery)
		}
	}
	if res.OrderID != 28 {
		t.Fatalf("orderId = %d, want 28", res.OrderID)
	}
}

// TestNewOrder_MissingRequiredFields 는 필수 파라미터 누락을 네트워크 호출 전에 잡는지 확인합니다.
func TestNewOrder_MissingRequiredFields(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		t.Fatal("필수 파라미터 누락 시 HTTP 요청이 발생하면 안 됩니다")
		return nil, nil
	})

	tests := []struct {
		name string
		req  *NewOrderRequest
	}{
		{"nil", nil},
		{"no symbol", &NewOrderRequest{Side: SideBuy, Type: OrderTypeLimit}},
		{"no side", &NewOrderRequest{Symbol: "BTCUSDT", Type: OrderTypeLimit}},
		{"no type", &NewOrderRequest{Symbol: "BTCUSDT", Side: SideBuy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := c.NewOrder(context.Background(), tt.req); err == nil {
				t.Fatal("에러가 반환되어야 합니다")
			}
		})
	}
}

// TestClient_SyncTimeReturnsServerTimeAndShiftsSignature 은 두 가지를 함께 고정합니다.
//  1. SyncTime 은 오프셋이 아니라 서버 시각 자체를 반환한다(-1021 회피용 timestamp 로 그대로 사용 가능).
//  2. 조회한 오프셋이 실제 서명 timestamp 에 반영된다.
//
// 과거에는 오프셋을 반환해 호출 측이 timestamp=871 처럼 보내 서명이 거부됐습니다.
func TestClient_SyncTimeReturnsServerTimeAndShiftsSignature(t *testing.T) {
	const serverNow = docTimestamp + 12_345 // 서버가 로컬보다 12.345초 앞선 상황

	var gotQuery string
	step := 0
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		step++
		if step == 1 {
			return newResponse(http.StatusOK, fmt.Sprintf(`{"serverTime":%d}`, serverNow)), nil
		}
		gotQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	got, err := c.SyncTime(context.Background())
	if err != nil {
		t.Fatalf("SyncTime: %v", err)
	}
	if got != serverNow {
		t.Fatalf("SyncTime = %d, want server time %d (오프셋을 반환하면 안 됩니다)", got, serverNow)
	}

	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/api/v3/account", nil, nil); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}

	want := fmt.Sprintf("timestamp=%d", serverNow)
	if !strings.Contains(gotQuery, want) {
		t.Fatalf("서명 timestamp 에 오프셋이 반영되지 않았습니다: %q (want %q)", gotQuery, want)
	}
}

// TestWithBaseURL_RedirectsRequestsAndEndpoints 은 테스트넷 같은 다른 엔드포인트로
// 실제 요청이 향하는지 확인합니다. TestnetBaseURL/WsApiTestnetBaseURL 상수는
// 라이브러리 공개 API(pkg 밖에서 쓰는 값)이므로 여기서 실제 효과를 고정합니다.
func TestWithBaseURL_RedirectsRequestsAndEndpoints(t *testing.T) {
	var gotHost, gotPath string

	c := NewClient("KEY", "SECRET", WithBaseURL(TestnetBaseURL))
	c.HttpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotHost, gotPath = req.URL.Host, req.URL.Path
		return newResponse(http.StatusOK, `{"serverTime":1}`), nil
	})}

	if _, err := c.SyncTime(context.Background()); err != nil {
		t.Fatalf("SyncTime: %v", err)
	}

	wantHost := strings.TrimPrefix(TestnetBaseURL, "https://")
	if gotHost != wantHost {
		t.Fatalf("host = %q, want %q", gotHost, wantHost)
	}
	if gotPath != "/api/v3/time" {
		t.Fatalf("path = %q, want /api/v3/time", gotPath)
	}
	if TestnetBaseURL == DefaultBaseURL {
		t.Fatal("TestnetBaseURL must differ from DefaultBaseURL")
	}
	if WsApiTestnetBaseURL == WsApiBaseURL {
		t.Fatal("WsApiTestnetBaseURL must differ from WsApiBaseURL")
	}
}
