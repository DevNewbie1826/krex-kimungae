package common

import (
	"context"
	"errors"
	"io"
	"net/http"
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
