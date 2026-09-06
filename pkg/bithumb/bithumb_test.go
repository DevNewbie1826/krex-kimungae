package bithumb

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goccy/go-json"
)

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
