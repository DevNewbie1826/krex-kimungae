package gzipclient

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/klauspost/compress/gzip"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func gzipBytes(t *testing.T, plain string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(plain)); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	return buf.Bytes()
}

func TestRoundTrip_GzipResponse_Decompresses(t *testing.T) {
	plain := `{"ok":true}`
	gzBytes := gzipBytes(t, plain)
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Accept-Encoding") != "gzip" {
			t.Fatalf("accept-encoding mismatch: got=%q", req.Header.Get("Accept-Encoding"))
		}
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(bytes.NewReader(gzBytes)),
			ContentLength: int64(len(gzBytes)),
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body failed: %v", err)
	}
	if string(body) != plain {
		t.Fatalf("body mismatch: got=%s", string(body))
	}
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("expected content-encoding removed, got=%q", resp.Header.Get("Content-Encoding"))
	}
}

func TestRoundTrip_NonGzipPassthrough(t *testing.T) {
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("plain")),
		}, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body failed: %v", err)
	}
	if string(body) != "plain" {
		t.Fatalf("body mismatch: got=%s", string(body))
	}
}

func TestRoundTrip_CorruptedGzip(t *testing.T) {
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(strings.NewReader("not-gzip")),
			ContentLength: 8, // "not-gzip" length
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	_, err = c.Do(req)
	if err == nil {
		t.Fatal("expected gzip initialization error")
	}
	if !strings.Contains(err.Error(), "gzip reader 초기화 실패") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNew_TransportPolicy(t *testing.T) {
	base := &http.Client{Transport: &http.Transport{}}
	c := New(base)

	gt, ok := c.Transport.(*gzipTransport)
	if !ok {
		t.Fatalf("transport type mismatch: %T", c.Transport)
	}

	tr, ok := gt.base.(*http.Transport)
	if !ok {
		t.Fatalf("base transport type mismatch: %T", gt.base)
	}
	if !tr.DisableCompression {
		t.Fatal("expected DisableCompression=true")
	}
	if tr.MaxIdleConnsPerHost < 100 {
		t.Fatalf("expected MaxIdleConnsPerHost >= 100, got=%d", tr.MaxIdleConnsPerHost)
	}
}

func TestRoundTrip_NoContent_ReturnsEarly(t *testing.T) {
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusNoContent,
			Header:        make(http.Header),
			Body:          io.NopCloser(strings.NewReader("")),
			ContentLength: 0,
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "https://api.test/v1/resource", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status mismatch: got=%d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("expected content-encoding removed, got=%q", resp.Header.Get("Content-Encoding"))
	}
}

func TestRoundTrip_ChunkedEmptyBody_ReturnsEarly(t *testing.T) {
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(strings.NewReader("")),
			ContentLength: -1,
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status mismatch: got=%d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("expected content-encoding removed, got=%q", resp.Header.Get("Content-Encoding"))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body failed: %v", err)
	}
	if string(body) != "" {
		t.Fatalf("expected empty body, got=%q", string(body))
	}
}
