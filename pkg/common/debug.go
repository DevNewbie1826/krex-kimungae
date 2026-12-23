package common

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

func shouldMaskHeader(key string) bool {
	lower := strings.ToLower(key)
	if lower == "authorization" || lower == "cookie" || lower == "set-cookie" {
		return true
	}

	// Binance 는 X-MBX-APIKEY 를 씁니다. "api-key"/"api_key" 만 보면 이 헤더를
	// 놓쳐 디버그 출력에 API 키가 평문으로 남습니다.
	if strings.Contains(lower, "apikey") {
		return true
	}

	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "api-key") || strings.Contains(lower, "api_key")
}

func shouldMaskQueryKey(key string) bool {
	lower := strings.ToLower(key)
	// Binance 서명 요청은 쿼리에 signature=<64 hex> 를 붙입니다. 이 값이 그대로
	// 남으면 디버그 로그만으로 서명 요청을 재현할 수 있으므로 가립니다.
	if lower == "signature" {
		return true
	}
	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key")
}

// redactedURL returns the URL string with values of credential-bearing query
// parameters (e.g. access_token, api_key, client_secret) replaced by
// "[redacted]" so debug output never leaks reusable credentials. Non-sensitive
// parameters and the raw query ordering are preserved as sent.
func redactedURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	if u.RawQuery == "" {
		return u.String()
	}

	parts := strings.Split(u.RawQuery, "&")
	for i, part := range parts {
		rawKey, _, _ := strings.Cut(part, "=")
		if rawKey == "" {
			continue
		}
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			key = rawKey
		}
		if shouldMaskQueryKey(key) {
			parts[i] = rawKey + "=[redacted]"
		}
	}

	cp := *u
	cp.RawQuery = strings.Join(parts, "&")
	return cp.String()
}

func writeDebugRequest(w io.Writer, req *http.Request) {
	fmt.Fprintf(w, "[REQUEST] %s %s\n", req.Method, redactedURL(req.URL))
	fmt.Fprintf(w, "[REQUEST] Content-Length: %d\n", req.ContentLength)
	fmt.Fprintln(w, "[REQUEST] Headers:")
	for name, values := range req.Header {
		for _, value := range values {
			if shouldMaskHeader(name) {
				fmt.Fprintf(w, "  %s: [redacted]\n", name)
				continue
			}
			fmt.Fprintf(w, "  %s: %s\n", name, value)
		}
	}
	fmt.Fprintln(w)
}

func writeDebugResponse(w io.Writer, res *http.Response, body []byte, previewSize int) {
	fmt.Fprintf(w, "[RESPONSE] %s\n", res.Status)
	fmt.Fprintln(w, "[RESPONSE] Headers:")
	for name, values := range res.Header {
		for _, value := range values {
			if shouldMaskHeader(name) {
				fmt.Fprintf(w, "  %s: [redacted]\n", name)
				continue
			}
			fmt.Fprintf(w, "  %s: %s\n", name, value)
		}
	}

	fmt.Fprintf(w, "[RESPONSE] Body preview (%d bytes):\n", previewSize)
	fmt.Fprintln(w, previewResponseBody(body, previewSize, res.Header))
	fmt.Fprintln(w)
}

func previewResponseBody(body []byte, previewSize int, header http.Header) string {
	if len(body) == 0 {
		return ""
	}

	if isBinaryContent(body, header) {
		return "<binary content skipped>"
	}

	if previewSize <= 0 || previewSize > len(body) {
		previewSize = len(body)
	}

	preview := string(body[:previewSize])
	if len(body) > previewSize {
		return fmt.Sprintf("%s... (truncated)", preview)
	}

	return preview
}

func isBinaryContent(body []byte, header http.Header) bool {
	contentType := strings.ToLower(header.Get("Content-Type"))
	if strings.Contains(contentType, "application/octet-stream") || strings.HasPrefix(contentType, "image/") || strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/") {
		return true
	}

	return bytes.IndexByte(body, 0) >= 0 || !utf8.Valid(body)
}
