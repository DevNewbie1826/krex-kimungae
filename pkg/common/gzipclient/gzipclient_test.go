package gzipclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

	// gzip.Reader 초기화는 첫 Read까지 지연되므로, 손상된 gzip 에러는 Do가 아닌
	// 첫 Read에서 반환됩니다 (std net/http의 gzip 처리와 동일한 계약).
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	_, err = io.ReadAll(resp.Body)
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

// TestClose_WhileReadInFlight_WaitsForReadBeforePooling은 Close가 in-flight
// Read를 기다린 뒤에야 gzip.Reader를 풀에 반환하는지 검증합니다.
// Read 도중 풀에 반환된 Reader를 다음 응답이 Reset하면 데이터 레이스와
// 압축 해제 상태 오염이 발생하므로, Close는 Read가 끝날 때까지 대기해야 합니다.
func TestClose_WhileReadInFlight_WaitsForReadBeforePooling(t *testing.T) {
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

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	// 첫 Read를 시작하면 init의 Peek이 첫 바디 바이트를 기다리며 블로킹됩니다.
	type readResult struct {
		n   int
		err error
	}
	readDone := make(chan readResult, 1)
	go func() {
		buf := make([]byte, 16)
		n, err := resp.Body.Read(buf)
		readDone <- readResult{n: n, err: err}
	}()

	// Read가 실제로 블로킹 상태에 진입할 때까지 기다립니다.
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(&body.reads) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if atomic.LoadInt32(&body.reads) == 0 {
		t.Fatal("read did not block on the gated body")
	}

	// Read가 진행 중일 때 Close를 호출하면, Close는 Read가 끝날 때까지
	// 풀 반환을 미뤄야 합니다 (즉시 반환하면 안 됩니다).
	closeDone := make(chan error, 1)
	go func() { closeDone <- resp.Body.Close() }()

	select {
	case err := <-closeDone:
		t.Fatalf("Close returned while Read was in flight: %v", err)
	case <-time.After(100 * time.Millisecond):
		// 정상 — Close는 in-flight Read를 기다립니다.
	}

	// 바디를 공개하면 Read가 끝나고, 그제서야 Close가 반환되어야 합니다.
	close(body.release)
	select {
	case r := <-readDone:
		// 작은 gzip 스트림은 한 번에 모두 버퍼링되어 데이터와 io.EOF가
		// 함께 반환될 수 있으므로, 데이터가 있으면 정상으로 간주합니다.
		if r.err != nil && r.err != io.EOF {
			t.Fatalf("read failed: %v", r.err)
		}
		if r.n == 0 {
			t.Fatal("expected read to return decompressed bytes")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read did not complete after release")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not return after the in-flight read completed")
	}

	if !body.closed {
		t.Fatal("underlying response body was not closed")
	}

	// 같은 풀의 gzip.Reader를 재사용하는 다음 응답도 정상적으로 압축을 풀어야 합니다.
	plain2 := `{"again":true}`
	req2, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.test/v2", nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}
	base2 := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(bytes.NewReader(gzipBytes(t, plain2))),
			ContentLength: -1,
		}
		res.Header.Set("Content-Encoding", "gzip")
		return res, nil
	})}
	c2 := New(base2)
	resp2, err := c2.Do(req2)
	if err != nil {
		t.Fatalf("second request failed: %v", err)
	}
	defer resp2.Body.Close()
	got, err := io.ReadAll(resp2.Body)
	if err != nil {
		t.Fatalf("second read failed: %v", err)
	}
	if string(got) != plain2 {
		t.Fatalf("second body mismatch: got=%q", string(got))
	}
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

// TestRead_ConcurrentGoroutines_NoRace은 두 고루틴이 하나의 pooledReadCloser에서
// 동시에 Read를 호출해도 데이터 레이스가 발생하지 않고, 압축 해제된 바이트가
// 온전하게 복원되는지 검증합니다. readSerial이 Read를 직렬화하므로 p.gz는
// 한 번에 하나의 고루틴만 사용합니다.
func TestRead_ConcurrentGoroutines_NoRace(t *testing.T) {
	plain := strings.Repeat("concurrent-read-", 64) // 1024 bytes
	body := &onceCloseBody{Reader: bytes.NewReader(gzipBytes(t, plain))}
	prc := &pooledReadCloser{body: body, gz: gzPool.Get().(*gzip.Reader)}
	defer prc.Close()

	var mu sync.Mutex
	var got []byte
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 7) // 홀수 크기 버퍼로 작은 Read를 강제
			for {
				n, err := prc.Read(buf)
				mu.Lock()
				got = append(got, buf[:n]...)
				mu.Unlock()
				if err != nil {
					if err != io.EOF {
						t.Errorf("read failed: %v", err)
					}
					return
				}
				if n == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()

	// readSerial이 Read를 직렬화하므로 각 Read는 스트림의 연속된 조각을
	// 반환합니다. 조각들이 스트림을 정확히 한 번씩 분할하므로, 반환된
	// 바이트의 멀티셋(정렬 후 비교)은 원문과 일치해야 합니다.
	gotSorted := slices.Clone(got)
	slices.Sort(gotSorted)
	wantSorted := []byte(plain)
	slices.Sort(wantSorted)
	if !bytes.Equal(gotSorted, wantSorted) {
		t.Fatalf("decompressed bytes mismatch: got %d bytes, want %d", len(got), len(plain))
	}
}

// closeUnblockBody는 Close가 호출될 때까지 첫 Read가 블로킹하는 바디입니다.
// 네트워크 Read가 끊기지 않고 멈춘(블로킹된) 응답 본문을 흉내 냅니다.
type closeUnblockBody struct {
	started    chan struct{} // 첫 Read 진입 시 닫힘
	closed     chan struct{} // Close 시 닫힘 — 블로킹 Read를 깨움
	startOnce  sync.Once
	closeOnce  sync.Once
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

