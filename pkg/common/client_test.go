package common

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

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

func TestDoQuery_NoAuth_DecodesResponse(t *testing.T) {
	called := false
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			called = true
			if req.Method != http.MethodGet {
				t.Fatalf("method mismatch: got=%s", req.Method)
			}
			if req.URL.String() != "https://api.test/v1/orders?a=1&b=true" {
				t.Fatalf("url mismatch: got=%s", req.URL.String())
			}
			if req.Header.Get("Accept") != "application/json" {
				t.Fatalf("accept mismatch: got=%q", req.Header.Get("Accept"))
			}
			return newResponse(http.StatusOK, `{"ok":true}`), nil
		}),
	}

	var out struct {
		OK bool `json:"ok"`
	}
	err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/orders", map[string]any{"b": true, "a": 1}, &out)
	if err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}
	if !called {
		t.Fatal("expected transport to be called")
	}
	if !out.OK {
		t.Fatal("expected decoded response")
	}
}

func TestDoQuery_EmptyQuery_NoTrailingQuestion(t *testing.T) {
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.String(), "?") {
				t.Fatalf("expected no trailing '?', got=%s", req.URL.String())
			}
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/accounts", nil, nil)
	if err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}
}

func TestDoQuery_AuthRequiresSigner(t *testing.T) {
	client := &BaseClient{BaseUrl: "https://api.test", HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{}`), nil
	})}

	err := client.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "Signer가 설정되지 않았습니다") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDoBody_AuthSignerReceivesSerializedBody(t *testing.T) {
	signerCalled := false
	var gotKeys []string
	var gotParams map[string]any

	client := &BaseClient{
		BaseUrl: "https://api.test",
		Signer: func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error {
			signerCalled = true
			gotKeys = append([]string(nil), keys...)
			gotParams = params
			if req.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("content-type mismatch: got=%q", req.Header.Get("Content-Type"))
			}
			return nil
		},
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("read body failed: %v", err)
			}
			if string(b) != `{"a":1}` {
				t.Fatalf("body mismatch: got=%s", string(b))
			}
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoBody(context.Background(), http.MethodPost, true, "/v1/orders", map[string]any{"a": 1}, nil)
	if err != nil {
		t.Fatalf("DoBody returned error: %v", err)
	}
	if !signerCalled {
		t.Fatal("expected signer to be called")
	}
	if len(gotKeys) != 1 || gotKeys[0] != "a" {
		t.Fatalf("signer keys mismatch: got=%v", gotKeys)
	}
	if gotParams == nil || gotParams["a"] != 1 {
		t.Fatalf("signer params mismatch: got=%v", gotParams)
	}
}

func TestDoBody_Headers_WithBody(t *testing.T) {
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Accept") != "application/json" {
				t.Fatalf("accept mismatch: got=%q", req.Header.Get("Accept"))
			}
			if req.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("content-type mismatch: got=%q", req.Header.Get("Content-Type"))
			}
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoBody(context.Background(), http.MethodPost, false, "/v1/orders", map[string]any{"a": 1}, nil)
	if err != nil {
		t.Fatalf("DoBody returned error: %v", err)
	}
}

func TestDoBody_NilBody_Semantics(t *testing.T) {
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("read body failed: %v", err)
			}
			if string(b) != "" {
				t.Fatalf("expected empty body for nil params, got=%q", string(b))
			}
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoBody(context.Background(), http.MethodPost, false, "/v1/orders", nil, nil)
	if err != nil {
		t.Fatalf("DoBody returned error: %v", err)
	}
}

func TestDoBody_ReturnsSerializationError(t *testing.T) {
	transportCalled := false
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			transportCalled = true
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoBody(context.Background(), http.MethodPost, false, "/v1/orders", map[string]any{"bad": func() {}}, nil)
	if err == nil {
		t.Fatal("expected serialization error")
	}
	if !strings.Contains(err.Error(), "body 직렬화 실패") {
		t.Fatalf("unexpected error: %v", err)
	}
	if transportCalled {
		t.Fatal("expected transport not to be called")
	}
}

func TestSend_Non2xx_UsesErrorDecoder(t *testing.T) {
	expected := errors.New("decoded")
	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusBadRequest, `{"error":{"name":"invalid","message":"bad"}}`), nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			if statusCode != http.StatusBadRequest {
				t.Fatalf("status mismatch: got=%d", statusCode)
			}
			return true, expected
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if !errors.Is(err, expected) {
		t.Fatalf("expected decode error: got=%v", err)
	}
}

func TestSend_Non2xx_DecoderNotMatched_ReturnsGenericStatusError(t *testing.T) {
	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusBadRequest, `{"message":"not business error"}`), nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			return false, nil
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if err == nil {
		t.Fatal("expected generic status error")
	}
	if !strings.Contains(err.Error(), "상태 코드 400") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSend_2xx_DecodeFailure_FallbackDecoderPromotesBusinessError(t *testing.T) {
	expected := errors.New("business error")
	decoderCalled := false

	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{"ok":"invalid","error":{"name":"invalid","message":"bad"}}`), nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			decoderCalled = true
			if statusCode != http.StatusOK {
				t.Fatalf("status mismatch: got=%d", statusCode)
			}
			body, readErr := io.ReadAll(r)
			if readErr != nil {
				t.Fatalf("read body failed: %v", readErr)
			}
			if !strings.Contains(string(body), `"error"`) {
				t.Fatalf("body mismatch: got=%s", string(body))
			}
			return true, expected
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	var out struct {
		OK bool `json:"ok"`
	}
	err = client.send(req, &out)
	if !decoderCalled {
		t.Fatal("expected fallback decoder to be called")
	}
	if !errors.Is(err, expected) {
		t.Fatalf("expected business error: got=%v", err)
	}
}

func TestSend_2xx_DecodeFailure_FallbackDecoderNotMatched_ReturnsDecodeError(t *testing.T) {
	decoderCalled := false
	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{"ok":"invalid"}`), nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			decoderCalled = true
			return false, nil
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	var out struct {
		OK bool `json:"ok"`
	}
	err = client.send(req, &out)
	if !decoderCalled {
		t.Fatal("expected fallback decoder to be called")
	}
	if err == nil {
		t.Fatal("expected JSON decode error")
	}
	if !strings.Contains(err.Error(), "JSON 파싱 실패") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSend_2xx_ValidPayload_DecodeSuccess(t *testing.T) {
	decoderCalled := false
	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{"ok":true}`), nil
		}),
		ErrorDecoder: func(body io.Reader, statusCode int) (bool, error) {
			decoderCalled = true
			return true, errors.New("should not be called")
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	var out struct {
		OK bool `json:"ok"`
	}
	err = client.send(req, &out)
	if err != nil {
		t.Fatalf("expected success: %v", err)
	}
	if decoderCalled {
		t.Fatal("expected decoder not to be called on valid payload")
	}
	if !out.OK {
		t.Fatal("expected decoded payload")
	}
}

func TestSignerInput_EqualsTransportQuery(t *testing.T) {
	var signerKeys []string
	var signerParams map[string]any
	client := &BaseClient{
		BaseUrl: "https://api.test",
		Signer: func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error {
			signerKeys = append([]string(nil), keys...)
			signerParams = params
			return nil
		},
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			signerQuery := BuildQueryParams(signerKeys, signerParams)
			if req.URL.RawQuery != signerQuery {
				t.Fatalf("signer/transport mismatch: signer=%q transport=%q", signerQuery, req.URL.RawQuery)
			}
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	err := client.DoQuery(context.Background(), http.MethodGet, true, "/v1/orders", map[string]any{
		"q":     "a b",
		"arr[]": []string{"x y"},
	}, nil)
	if err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}
}

func TestDoQuery_ContextDeadlineExceeded(t *testing.T) {
	client := &BaseClient{
		BaseUrl: "https://api.test",
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := client.DoQuery(ctx, http.MethodGet, false, "/v1/accounts", nil, nil)
	if err == nil {
		t.Fatal("expected context deadline error")
	}
	if !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("unexpected error: %v", err)
	}
}

type nopGetBodyReader struct {
	data []byte
	pos  int
}

func (r *nopGetBodyReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}

	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

func TestBaseClient_DebugOff_NoLogs(t *testing.T) {
	var logs bytes.Buffer
	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusNoContent, ""), nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1/health", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if err != nil {
		t.Fatalf("send returned error: %v", err)
	}

	if got := logs.String(); got != "" {
		t.Fatalf("unexpected debug logs when debug is off: %q", got)
	}
}

func TestBaseClient_DebugOn_LogsRequestAndResponseMeta(t *testing.T) {
	var logs bytes.Buffer
	res := newResponse(http.StatusOK, `{"ok":true}`)
	res.Status = "200 OK"
	res.Header.Set("Content-Type", "application/json")
	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet {
				t.Fatalf("method mismatch: got=%s", req.Method)
			}
			if req.URL.String() != "https://api.test/v1/orders?x=1" {
				t.Fatalf("request url mismatch: got=%s", req.URL.String())
			}
			if req.Header.Get("X-Debug") != "enabled" {
				t.Fatalf("header mismatch: got=%q", req.Header.Get("X-Debug"))
			}

			return res, nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1/orders?x=1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	req.Header.Set("X-Debug", "enabled")

	err = client.send(req, nil)
	if err != nil {
		t.Fatalf("send returned error: %v", err)
	}

	got := logs.String()
	if !strings.Contains(got, "[REQUEST] GET https://api.test/v1/orders?x=1") {
		t.Fatalf("missing request log: %q", got)
	}
	if !strings.Contains(got, "[REQUEST] Headers:") {
		t.Fatalf("missing request headers log: %q", got)
	}
	if !strings.Contains(got, "[RESPONSE] 200 OK") {
		t.Fatalf("missing response log: %q", got)
	}
	if !strings.Contains(got, "[RESPONSE] Headers:") {
		t.Fatalf("missing response headers log: %q", got)
	}
	if !strings.Contains(got, "Content-Type: application/json") {
		t.Fatalf("missing response content-type log: %q", got)
	}
	if !strings.Contains(got, `"ok":true`) {
		t.Fatalf("missing response body preview: %q", got)
	}
}

func TestBaseClient_DebugOn_MasksSensitiveHeaders(t *testing.T) {
	var logs bytes.Buffer
	res := newResponse(http.StatusOK, `{"ok":true}`)
	res.Status = "200 OK"
	res.Header.Set("Content-Type", "application/json")
	res.Header.Set("Set-Cookie", "session=abc")
	res.Header.Set("X-Secret", "top-secret")

	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("X-Api-Key") != "key-abc" {
				t.Fatalf("api key header mismatch: got=%q", req.Header.Get("X-Api-Key"))
			}
			if req.Header.Get("Authorization") != "Bearer token" {
				t.Fatalf("authorization header mismatch: got=%q", req.Header.Get("Authorization"))
			}
			if req.Header.Get("Cookie") != "k=v" {
				t.Fatalf("cookie header mismatch: got=%q", req.Header.Get("Cookie"))
			}
			if req.Header.Get("X-My-Token") != "value" {
				t.Fatalf("token header mismatch: got=%q", req.Header.Get("X-My-Token"))
			}
			if req.Header.Get("X-Normal") != "visible" {
				t.Fatalf("normal header mismatch: got=%q", req.Header.Get("X-Normal"))
			}

			return res, nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.test/v1/orders", strings.NewReader(`{"a":1}`))
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	req.Header.Set("X-Api-Key", "key-abc")
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("Cookie", "k=v")
	req.Header.Set("X-My-Token", "value")
	req.Header.Set("X-Normal", "visible")

	err = client.send(req, nil)
	if err != nil {
		t.Fatalf("send returned error: %v", err)
	}

	got := logs.String()
	if !strings.Contains(got, "  Authorization: [redacted]") {
		t.Fatalf("authorization not redacted: %q", got)
	}
	if !strings.Contains(got, "  X-Api-Key: [redacted]") {
		t.Fatalf("api key not redacted: %q", got)
	}
	if !strings.Contains(got, "  Cookie: [redacted]") {
		t.Fatalf("cookie not redacted: %q", got)
	}
	if !strings.Contains(got, "  X-My-Token: [redacted]") {
		t.Fatalf("token not redacted: %q", got)
	}
	if !strings.Contains(got, "  X-Normal: visible") {
		t.Fatalf("normal header changed unexpectedly: %q", got)
	}
	if !strings.Contains(got, "  Set-Cookie: [redacted]") {
		t.Fatalf("response sensitive header not redacted: %q", got)
	}
	if !strings.Contains(got, "  X-Secret: [redacted]") {
		t.Fatalf("response secret not redacted: %q", got)
	}
}

func TestBaseClient_DebugOn_Non2xx_PreservesErrorDecoderBehavior(t *testing.T) {
	var logs bytes.Buffer
	expected := errors.New("decoded business error")

	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			res := newResponse(http.StatusBadRequest, `{"error":"bad"}`)
			res.Status = "400 Bad Request"
			return res, nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			if statusCode != http.StatusBadRequest {
				t.Fatalf("unexpected status in decoder: %d", statusCode)
			}
			return true, expected
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1/orders", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if !errors.Is(err, expected) {
		t.Fatalf("expected decoder error, got=%v", err)
	}
	if !strings.Contains(logs.String(), "[RESPONSE] 400 Bad Request") {
		t.Fatalf("debug response logs missing for non-2xx path: %q", logs.String())
	}
}

func TestBaseClient_DebugOn_TransportError_NoPanic(t *testing.T) {
	var logs bytes.Buffer
	transportErr := errors.New("transport unavailable")

	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return nil, transportErr
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1/transport", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if err == nil {
		t.Fatal("expected transport error")
	}
	if !strings.Contains(err.Error(), "API 요청 실패") {
		t.Fatalf("unexpected send error: %v", err)
	}

	got := logs.String()
	if !strings.Contains(got, "[REQUEST] GET https://api.test/v1/transport") {
		t.Fatalf("request log missing on transport error: %q", got)
	}
	if strings.Contains(got, "[RESPONSE]") {
		t.Fatalf("response log should not be written when transport errors: %q", got)
	}
}

func TestBaseClient_DebugOn_NoContent_204_NoPanic(t *testing.T) {
	var logs bytes.Buffer
	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			res := newResponse(http.StatusNoContent, "")
			res.Status = "204 No Content"
			return res, nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "https://api.test/v1/no-content", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if err != nil {
		t.Fatalf("send returned error: %v", err)
	}

	if !strings.Contains(logs.String(), "[REQUEST] DELETE https://api.test/v1/no-content") {
		t.Fatalf("missing request debug log: %q", logs.String())
	}
	if !strings.Contains(logs.String(), "[RESPONSE] 204 No Content") {
		t.Fatalf("missing response debug log: %q", logs.String())
	}
}

func TestBaseClient_DebugOn_RequestBodyNil_GetBodySkipsSafePath(t *testing.T) {
	var logs bytes.Buffer
	client := &BaseClient{
		debugWriter: &logs,
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{"ok":true}`), nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.test/v1/body", &nopGetBodyReader{data: []byte(`{"secret":"token"`)})
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	req.GetBody = nil

	err = client.send(req, nil)
	if err != nil {
		t.Fatalf("send returned error: %v", err)
	}

	got := logs.String()
	if strings.Contains(got, `"secret":"token"`) {
		t.Fatalf("request body should not be logged, but found in logs: %q", got)
	}
	if !strings.Contains(got, "[REQUEST] POST https://api.test/v1/body") {
		t.Fatalf("missing request log: %q", got)
	}
}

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
