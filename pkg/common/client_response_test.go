package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
