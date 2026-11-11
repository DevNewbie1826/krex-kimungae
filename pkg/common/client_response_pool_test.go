package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSend_PooledBuffer_DecodedStringsSurviveBufferReuse(t *testing.T) {
	// Given: sequential non-debug responses decode string values from pooled buffers.
	payloadA := `{"id":"alpha","payload":"` + strings.Repeat("A", 700) + `"}`
	payloadB := `{"id":"beta","payload":"` + strings.Repeat("B", 900) + `"}`
	payloadC := `{"id":"gamma","payload":"` + strings.Repeat("C", 1100) + `"}`
	payloads := []string{payloadA, payloadB, payloadC, payloadA, payloadB, payloadC}

	type outT struct {
		ID      string `json:"id"`
		Payload string `json:"payload"`
	}

	i := 0
	client := &BaseClient{
		HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
			p := payloads[i%len(payloads)]
			i++
			res := newResponse(http.StatusOK, p)
			res.ContentLength = int64(len(p))
			return res, nil
		}),
	}

	outs := make([]outT, 0, 24)
	// When: enough responses run to recycle pooled buffers across later reads.
	for n := 0; n < 24; n++ {
		var out outT
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
		if err != nil {
			t.Fatalf("request create failed: %v", err)
		}
		if err := client.send(req, &out); err != nil {
			t.Fatalf("send failed: %v", err)
		}
		outs = append(outs, out)
	}

	// Then: earlier decoded strings remain intact after later responses reused buffers.
	for n, out := range outs {
		wantID := []string{"alpha", "beta", "gamma", "alpha", "beta", "gamma"}[n%6]
		wantPayload := map[string]string{
			"alpha": strings.Repeat("A", 700),
			"beta":  strings.Repeat("B", 900),
			"gamma": strings.Repeat("C", 1100),
		}[wantID]
		if out.ID != wantID || out.Payload != wantPayload {
			t.Fatalf("decoded result changed at %d: got id=%q len=%d want=%q len=%d", n, out.ID, len(out.Payload), wantID, len(wantPayload))
		}
	}
}

func TestSend_OversizedResponseBuffer_NotRetainedAcrossRequests(t *testing.T) {
	// Given: a response larger than the 1 MiB pool cap, followed by normal responses.
	largePayload := `{"id":"large","payload":"` + strings.Repeat("L", (1<<20)+4096) + `"}`
	smallPayload := `{"id":"small","payload":"ok"}`
	payloads := []string{largePayload, smallPayload, largePayload, smallPayload}
	i := 0
	client := &BaseClient{
		HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
			p := payloads[i%len(payloads)]
			i++
			return newResponse(http.StatusOK, p), nil
		}),
	}

	type outT struct {
		ID      string `json:"id"`
		Payload string `json:"payload"`
	}

	// When/Then: oversized and subsequent responses decode correctly.
	for n, wantID := range []string{"large", "small", "large", "small"} {
		var out outT
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
		if err != nil {
			t.Fatalf("request create failed: %v", err)
		}
		if err := client.send(req, &out); err != nil {
			t.Fatalf("send %d failed: %v", n, err)
		}
		if out.ID != wantID {
			t.Fatalf("send %d: id=%q want=%q", n, out.ID, wantID)
		}
		if wantID == "large" && len(out.Payload) != (1<<20)+4096 {
			t.Fatalf("large payload length=%d", len(out.Payload))
		}
		if wantID == "small" && out.Payload != "ok" {
			t.Fatalf("small payload=%q", out.Payload)
		}
	}
}

func TestSend_FallbackDecoder_PooledPathReceivesStableBody(t *testing.T) {
	// Given: 2xx decode failure in non-debug path triggers fallback decoder.
	businessErr := errors.New("business")
	payload := `{"ok":true,"count":"bad","tail":"` + strings.Repeat("z", 2048) + `"}`
	var seen string
	client := &BaseClient{
		HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, payload), nil
		}),
		ErrorDecoder: func(r io.Reader, statusCode int) (bool, error) {
			if statusCode != http.StatusOK {
				t.Fatalf("status=%d", statusCode)
			}
			b, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("read fallback: %v", err)
			}
			seen = string(b)
			return true, businessErr
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	var out struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
	}
	err = client.send(req, &out)
	if !errors.Is(err, businessErr) {
		t.Fatalf("err=%v", err)
	}
	if seen != payload {
		t.Fatalf("fallback body length=%d want=%d", len(seen), len(payload))
	}
}

func TestSend_PooledPath_ChunkedBodyDecodes(t *testing.T) {
	// Given: body arrives in chunks with unknown content length.
	payload := `{"items":[` + strings.TrimSuffix(strings.Repeat(`{"v":1},`, 200), ",") + `]}`
	client := &BaseClient{
		HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
			res := &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Header:        make(http.Header),
				ContentLength: -1,
				Body:          io.NopCloser(&chunkedStringReader{s: payload, n: 17}),
			}
			return res, nil
		}),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	var out struct {
		Items []struct {
			V int `json:"v"`
		} `json:"items"`
	}
	if err := client.send(req, &out); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if len(out.Items) != 200 {
		t.Fatalf("items=%d", len(out.Items))
	}
}

type chunkedStringReader struct {
	s string
	n int
}

func (r *chunkedStringReader) Read(p []byte) (int, error) {
	if r.s == "" {
		return 0, io.EOF
	}
	k := r.n
	if k <= 0 || k > len(p) {
		k = len(p)
	}
	if k > len(r.s) {
		k = len(r.s)
	}
	copy(p, r.s[:k])
	r.s = r.s[k:]
	return k, nil
}
