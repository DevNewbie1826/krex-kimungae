package common

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBaseClient_DebugPreservesWireRequestAndDecodedResponse(t *testing.T) {
	// Given
	type requestSnapshot struct{ method, uri, auth, contentType, body string }
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	requests := make(chan requestSnapshot, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		requests <- requestSnapshot{r.Method, r.RequestURI, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(body)}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "response-secret")
		if _, err := io.WriteString(w, `{"ok":true}`); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()
	var logs bytes.Buffer
	client := NewClient(server.URL, "api-key", "api-secret", "passphrase", func(_ *BaseClient, _ []string, _ map[string]any, r *http.Request) error {
		r.Header.Set("Authorization", "Bearer header-secret")
		return nil
	}, nil, WithDebug(&logs))
	var out struct {
		OK bool `json:"ok"`
	}
	// When
	err := client.DoBody(ctx, http.MethodPost, true, "/orders?api_key=wire-secret&x=%2F", map[string]any{"secret": "request-secret"}, &out)
	// Then
	if err != nil || !out.OK {
		t.Fatalf("result=%+v err=%v", out, err)
	}
	var got requestSnapshot
	select {
	case got = <-requests:
	case <-ctx.Done():
		t.Fatalf("request not observed: %v", ctx.Err())
	}
	want := requestSnapshot{http.MethodPost, "/orders?api_key=wire-secret&x=%2F", "Bearer header-secret", "application/json", `{"secret":"request-secret"}`}
	if got != want {
		t.Fatalf("wire request=%+v want=%+v", got, want)
	}
	for _, secret := range []string{"wire-secret", "header-secret", "request-secret", "response-secret"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("credential %q leaked: %s", secret, logs.String())
		}
	}
	if !strings.Contains(logs.String(), "api_key=[redacted]&x=%2F") || !strings.Contains(logs.String(), `{"ok":true}`) {
		t.Fatalf("missing debug metadata: %s", logs.String())
	}
}

type clientFailingDebugWriter struct{ calls int }

func (w *clientFailingDebugWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("debug sink failed")
}

func TestBaseClient_DebugWriterFailureDoesNotChangeResult(t *testing.T) {
	// Given
	writer := &clientFailingDebugWriter{}
	client := &BaseClient{debugWriter: writer, HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})}
	var out struct {
		OK bool `json:"ok"`
	}
	// When
	err := client.DoQuery(context.Background(), http.MethodGet, false, "https://api.test/v1", nil, &out)
	// Then
	if err != nil || !out.OK || writer.calls == 0 {
		t.Fatalf("out=%+v err=%v writes=%d", out, err, writer.calls)
	}
}

func TestNewClient_DefaultsAndOptionOrder(t *testing.T) {
	// Given
	var first, second bytes.Buffer
	var seen []io.Writer
	// When
	client := NewClient("https://api.test", "key", "secret", "phrase", nil, nil,
		WithDebug(&first), func(c *BaseClient) { seen = append(seen, c.debugWriter) }, WithDebug(&second))
	// Then
	if client.BaseUrl != "https://api.test" || client.ApiKey != "key" || client.ApiSecretKey != "secret" || client.Passphrase != "phrase" {
		t.Fatalf("constructor credentials/url changed")
	}
	if client.HttpClient == nil || client.HttpClient.Transport == nil {
		t.Fatal("missing gzip HTTP client")
	}
	if client.Signer != nil || client.ErrorDecoder != nil {
		t.Fatal("nil callbacks changed")
	}
	if client.debugBodyPreviewSize != 2048 {
		t.Fatalf("preview size=%d", client.debugBodyPreviewSize)
	}
	if len(seen) != 1 || seen[0] != &first || client.debugWriter != &second {
		t.Fatal("options not applied in order")
	}
}
