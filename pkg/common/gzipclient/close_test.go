package gzipclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/gzip"
)

// onceCloseBody는 두 번째 Close에서 에러를 반환하는 바디입니다.
// io.ReadCloser 구현체가 이중 Close를 안전하게 처리해야 한다는 보장이
// 없음을 흉내 내어, 본문이 정확히 한 번만 닫히는지 검증합니다.
type onceCloseBody struct {
	io.Reader
	mu     sync.Mutex
	closed int
}

func (b *onceCloseBody) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed++
	if b.closed > 1 {
		return errors.New("double close")
	}
	return nil
}

func (b *onceCloseBody) closeCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

// TestClose_AfterInitFailure_ClosesBodyOnce은 gzip 초기화 실패 시 init이 본문을
// 닫은 뒤, 호출자의 Close가 본문을 두 번 닫지 않는지 검증합니다.
func TestClose_AfterInitFailure_ClosesBodyOnce(t *testing.T) {
	body := &onceCloseBody{Reader: strings.NewReader("not-gzip")}
	base := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          body,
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

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	// 첫 Read에서 gzip 초기화가 실패하면 init이 본문을 닫아야 합니다.
	_, err = io.ReadAll(resp.Body)
	if err == nil {
		t.Fatal("expected gzip initialization error")
	}
	if got := body.closeCount(); got != 1 {
		t.Fatalf("init failure should close body once, got=%d", got)
	}

	// 이후 Close에서 본문을 다시 닫으면 안 됩니다.
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}
	if got := body.closeCount(); got != 1 {
		t.Fatalf("body closed more than once: %d", got)
	}
}

// closeUnblockBody는 Close가 호출될 때까지 첫 Read가 블로킹하는 바디입니다.
// 네트워크 Read가 끊기지 않고 멈춘(블로킹된) 응답 본문을 흉내 냅니다.
type closeUnblockBody struct {
	started   chan struct{} // 첫 Read 진입 시 닫힘
	closed    chan struct{} // Close 시 닫힘 — 블로킹 Read를 깨움
	startOnce sync.Once
	closeOnce sync.Once
}

func (b *closeUnblockBody) Read(p []byte) (int, error) {
	b.startOnce.Do(func() { close(b.started) })
	<-b.closed
	return 0, errors.New("body closed while read blocked")
}

func (b *closeUnblockBody) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return nil
}

// TestClose_UnblocksBlockedRead은 블로킹된 in-flight Read가 있어도 Close가
// 즉시 반환하는지 검증합니다. Close는 먼저 본문을 닫아 Read를 깨운 뒤
// readSerial을 기다리므로, 네트워크 Read가 멈춘 상황에서도 교착 없이 반환합니다.
func TestClose_UnblocksBlockedRead(t *testing.T) {
	body := &closeUnblockBody{started: make(chan struct{}), closed: make(chan struct{})}
	prc := &pooledReadCloser{body: body, gz: gzPool.Get().(*gzip.Reader)}

	type readResult struct {
		n   int
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		buf := make([]byte, 16)
		n, err := prc.Read(buf)
		readDone <- readResult{n: n, err: err}
	}()

	// Read가 init의 Peek에서 본문 Read에 블로킹될 때까지 기다립니다.
	select {
	case <-body.started:
	case <-time.After(3 * time.Second):
		t.Fatal("read did not block on the slow body")
	}

	// 본문을 닫지 않고는 절대 반환하지 않던 Read가 있더라도 Close는 즉시 반환해야 합니다.
	closeDone := make(chan error, 1)
	go func() { closeDone <- prc.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked waiting for the in-flight read")
	}

	// Close가 본문을 닫았으므로 블로킹되었던 Read는 에러를 반환해야 합니다.
	select {
	case r := <-readDone:
		if r.err == nil {
			t.Fatal("expected blocked read to return an error after Close")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked read did not return after Close")
	}
}

// TestClose_Repeated_IsIdempotent은 반복된 Close가 안전한지 검증합니다.
// 두 번째 Close는 조용히 무시되어야 하며, 원본 본문은 정확히 한 번만
// 닫혀야 합니다. Close 이후의 Read는 errReadClosed를 반환해야 합니다.
func TestClose_Repeated_IsIdempotent(t *testing.T) {
	plain := strings.Repeat("y", 512)
	body := &onceCloseBody{Reader: bytes.NewReader(gzipBytes(t, plain))}
	prc := &pooledReadCloser{body: body, gz: gzPool.Get().(*gzip.Reader)}

	buf := make([]byte, 8)
	if _, err := prc.Read(buf); err != nil {
		t.Fatalf("read failed: %v", err)
	}

	if err := prc.Close(); err != nil {
		t.Fatalf("first close failed: %v", err)
	}
	if err := prc.Close(); err != nil {
		t.Fatalf("second close failed: %v", err)
	}
	if got := body.closeCount(); got != 1 {
		t.Fatalf("body closed %d times, want exactly 1", got)
	}

	n, err := prc.Read(buf)
	if n != 0 || !errors.Is(err, errReadClosed) {
		t.Fatalf("read after close: n=%d err=%v", n, err)
	}
}
