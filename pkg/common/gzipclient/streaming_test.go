package gzipclient

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// gatedBody는 첫 Read가 release 채널이 닫힐 때까지 블로킹하는 바디입니다.
// chunked 응답이 헤더 이후 첫 바디 바이트를 지연하는 상황을 흉내 냅니다.
type gatedBody struct {
	io.Reader
	release chan struct{}
	reads   int32
	closed  bool
}

func (b *gatedBody) Read(p []byte) (int, error) {
	if atomic.AddInt32(&b.reads, 1) == 1 {
		<-b.release
	}
	return b.Reader.Read(p)
}

func (b *gatedBody) Close() error {
	b.closed = true
	return nil
}

func TestRoundTrip_ChunkedGzip_ReturnsBeforeFirstBodyByte(t *testing.T) {
	plain := `{"ok":true}`
	gz := gzipBytes(t, plain)
	body := &gatedBody{Reader: bytes.NewReader(gz), release: make(chan struct{})}

	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          body,
			ContentLength: -1, // chunked
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}

	c := New(base)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v1", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	// 첫 바디 바이트가 도착하기 전에도 Do가 반환되어야 합니다.
	type doResult struct {
		resp *http.Response
		err  error
	}
	done := make(chan doResult, 1)
	go func() {
		resp, err := c.Do(req)
		done <- doResult{resp: resp, err: err}
	}()

	var resp *http.Response
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("request failed: %v", r.err)
		}
		resp = r.resp
	case <-time.After(3 * time.Second):
		t.Fatal("Do blocked waiting for the first body byte")
	}
	defer resp.Body.Close()

	// RoundTrip 중에는 바디가 읽히지 않아야 합니다.
	if got := atomic.LoadInt32(&body.reads); got != 0 {
		t.Fatalf("response body was pre-read during RoundTrip: reads=%d", got)
	}
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatalf("expected content-encoding removed, got=%q", resp.Header.Get("Content-Encoding"))
	}

	// 바디 데이터를 공개한 뒤 정상적으로 압축이 해제되는지 확인합니다.
	close(body.release)
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body failed: %v", err)
	}
	if string(got) != plain {
		t.Fatalf("body mismatch: got=%q", string(got))
	}
}

// neverEOFBody는 데이터를 모두 소진한 뒤 EOF 대신 영원히 블로킹하는 바디입니다.
// 무한/스트리밍 gzip 응답을 흉내 내어 Close가 drain하지 않는지 검증합니다.
type neverEOFBody struct {
	r      *bytes.Reader
	wait   chan struct{} // 닫히지 않는 채널 — 소진 후 Read는 영원히 블로킹
	closed bool
}

func (b *neverEOFBody) Read(p []byte) (int, error) {
	if b.r.Len() == 0 {
		<-b.wait
		return 0, nil
	}
	return b.r.Read(p)
}

func (b *neverEOFBody) Close() error {
	b.closed = true
	return nil
}

func TestClose_PartiallyReadGzipBody_ReturnsPromptly(t *testing.T) {
	plain := strings.Repeat("x", 4096)
	gz := gzipBytes(t, plain)
	body := &neverEOFBody{r: bytes.NewReader(gz), wait: make(chan struct{})}

	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          body,
			ContentLength: int64(len(gz)),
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

	// 일부만 읽고 Close합니다. Close가 스트림 전체를 소진(drain)하지 않고
	// 즉시 반환해야 합니다.
	buf := make([]byte, 16)
	n, err := resp.Body.Read(buf)
	if err != nil {
		t.Fatalf("partial read failed: %v", err)
	}
	if n == 0 {
		t.Fatal("expected partial read to return bytes")
	}

	done := make(chan error, 1)
	go func() { done <- resp.Body.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("close failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close blocked draining the gzip stream")
	}

	if !body.closed {
		t.Fatal("underlying response body was not closed")
	}
}
