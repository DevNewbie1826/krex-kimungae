package common

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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

// TestDo_JSONBodied5xxKeepsStatusCode 는 본문이 에러 JSON 인 5xx 에서도
// 상태 코드를 보존하는지 봅니다.
//
// 보존하지 않으면 호출자는 "거래소가 명확히 거부했다" 와 "요청이 접수됐을
// 수 있다" 를 구분할 수 없습니다. 주문 경로는 이 구분으로 재시도 여부를
// 정하므로, 5xx 를 확실한 거부로 오분류하면 이중 주문이 나갑니다.
func TestDo_JSONBodied5xxKeepsStatusCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"code":-1000,"msg":"internal error"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "", "", "", nil, func(r io.Reader, status int) (bool, error) {
		var e struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.NewDecoder(r).Decode(&e); err != nil {
			return false, nil
		}
		if e.Code != 0 || e.Msg != "" {
			return true, errors.New(e.Msg)
		}
		return false, nil
	})
	var out map[string]any
	err := c.DoQuery(context.Background(), http.MethodGet, false, "/x", nil, &out)
	if err == nil {
		t.Fatal("5xx 인데 에러가 없습니다")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Fatalf("상태 코드가 사라졌습니다: %v", err)
	}
}
