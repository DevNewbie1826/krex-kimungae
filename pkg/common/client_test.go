package common

import (
	"context"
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
