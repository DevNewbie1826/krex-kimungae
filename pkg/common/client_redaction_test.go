package common

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRedactedURL_MasksCredentialQueryValues(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		secrets []string
		kept    []string
	}{
		{
			name:    "access_token",
			raw:     "https://api.test/v1/ticker?access_token=abc123&market=KRW-BTC",
			secrets: []string{"abc123"},
			kept:    []string{"market=KRW-BTC"},
		},
		{
			name:    "api_key",
			raw:     "https://api.test/v1/orders?api_key=key-xyz&count=5",
			secrets: []string{"key-xyz"},
			kept:    []string{"count=5"},
		},
		{
			name:    "secret",
			raw:     "https://api.test/v1/private?client_secret=s3cr3t&nonce=1",
			secrets: []string{"s3cr3t"},
			kept:    []string{"nonce=1"},
		},
		{
			name:    "mixed case",
			raw:     "https://api.test/v1/private?API_KEY=xyz&ACCESS_TOKEN=abc&TS=1",
			secrets: []string{"xyz", "abc"},
			kept:    []string{"TS=1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.raw)
			if err != nil {
				t.Fatalf("url parse failed: %v", err)
			}
			got := redactedURL(u)
			for _, secret := range tc.secrets {
				if strings.Contains(got, secret) {
					t.Fatalf("credential leaked in redacted URL %q: %q", got, secret)
				}
			}
			if !strings.Contains(got, "[redacted]") {
				t.Fatalf("expected redaction marker in URL: %q", got)
			}
			for _, keep := range tc.kept {
				if !strings.Contains(got, keep) {
					t.Fatalf("non-credential query parameter lost in %q: %q", got, keep)
				}
			}
		})
	}
}

// TestRedactedURL_MasksSignaturePreservingQuery 는 Binance 서명 쿼리 파라미터가
// 대소문자와 무관하게 가려지고, 키 이름·쿼리 순서·다른 파라미터는 그대로인지 확인합니다.
func TestRedactedURL_MasksSignaturePreservingQuery(t *testing.T) {
	const signature = "c8db56825ae71d6d79447849e617115f4a920fa2acdcab2b053c4b2838bd6b71"

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "lowercase signature",
			raw:  "https://api.test/api/v3/account?timestamp=1499827319559&recvWindow=5000&signature=" + signature,
			want: "https://api.test/api/v3/account?timestamp=1499827319559&recvWindow=5000&signature=[redacted]",
		},
		{
			name: "mixed case Signature",
			raw:  "https://api.test/api/v3/account?symbol=BTCUSDT&Signature=" + signature + "&limit=10",
			want: "https://api.test/api/v3/account?symbol=BTCUSDT&Signature=[redacted]&limit=10",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.raw)
			if err != nil {
				t.Fatalf("url parse failed: %v", err)
			}
			got := redactedURL(u)
			if got != tc.want {
				t.Fatalf("redacted URL=%q want=%q", got, tc.want)
			}
			if strings.Contains(got, signature) {
				t.Fatalf("signature leaked in redacted URL: %q", got)
			}
		})
	}
}

func TestRedactedURL_NoQueryOrNil_Passthrough(t *testing.T) {
	if got := redactedURL(nil); got != "" {
		t.Fatalf("nil URL should produce empty string, got=%q", got)
	}

	u, err := url.Parse("https://api.test/v1/ticker")
	if err != nil {
		t.Fatalf("url parse failed: %v", err)
	}
	if got := redactedURL(u); got != u.String() {
		t.Fatalf("URL without query changed: got=%q want=%q", got, u.String())
	}
}

// TestDebugOutput_MasksBinanceAPIKeyHeader 는 디버그 출력이 Binance 인증 헤더
// (X-MBX-APIKEY)를 평문으로 남기지 않는지 확인합니다. 이 헤더는 "api-key" 도
// "api_key" 도 아니어서 기존 규칙을 그대로 통과했습니다.
func TestDebugOutput_MasksBinanceAPIKeyHeader(t *testing.T) {
	const sentinel = "APIKEY_SENTINEL_123"

	cases := []string{
		"X-MBX-APIKEY",
		"x-mbx-apikey",
		"X-APIKEY",
		"ApiKey",
	}

	for _, header := range cases {
		t.Run(header, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://example.com/api/v3/account?symbol=BTCUSDT", nil)
			req.Header.Set(header, sentinel)

			var out bytes.Buffer
			writeDebugRequest(&out, req)

			if strings.Contains(out.String(), sentinel) {
				t.Fatalf("debug output leaked the API key from %s:\n%s", header, out.String())
			}
			// net/http 정규화(canonical MIME)로 헤더 이름의 대소문자가 바뀌므로
			// 출력에서 "[redacted]" 표시만 확인합니다.
			if !strings.Contains(strings.ToLower(out.String()), "apikey: [redacted]") &&
				!strings.Contains(strings.ToLower(out.String()), "x-mbx-apikey: [redacted]") {
				t.Fatalf("expected %s to be masked, got:\n%s", header, out.String())
			}
		})
	}
}
