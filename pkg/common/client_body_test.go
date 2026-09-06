package common

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
