package common

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
)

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
