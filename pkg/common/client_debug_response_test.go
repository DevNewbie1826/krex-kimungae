package common

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
