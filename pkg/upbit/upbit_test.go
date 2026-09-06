package upbit

import (
	"io"
	"net/http"
	"strings"
	"testing"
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
