package common

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
	client := NewClient("https://api.test", "", "", "", nil, nil, WithDebug(&logs), WithDebug(nil))
	client.HttpClient = newHTTPClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusNoContent, ""), nil
	})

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
