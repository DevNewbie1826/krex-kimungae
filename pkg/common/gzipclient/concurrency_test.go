package gzipclient

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"runtime/trace"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klauspost/compress/gzip"
)

// inFlightBody keeps the real pooled Read in flight until its ownership is observed.
type inFlightBody struct {
	io.Reader
	started   chan struct{}
	closed    chan struct{}
	release   chan struct{}
	closes    atomic.Int32
	startOnce sync.Once
}

func (b *inFlightBody) Read(p []byte) (int, error) {
	b.startOnce.Do(func() { close(b.started) })
	<-b.release
	return b.Reader.Read(p)
}

func (b *inFlightBody) Close() error {
	if b.closes.Add(1) == 1 {
		close(b.closed)
	}
	return nil
}

// TestClose_WhileReadInFlight_WaitsForReadBeforePooling은 Close가 in-flight
// Read를 기다린 뒤에야 gzip.Reader를 풀에 반환하는지 검증합니다.
// Read 도중 풀에 반환된 Reader를 다음 응답이 Reset하면 데이터 레이스와
// 압축 해제 상태 오염이 발생하므로, Close는 Read가 끝날 때까지 대기해야 합니다.
func TestClose_WhileReadInFlight_WaitsForReadBeforePooling(t *testing.T) {
	decoder := *closeDecoder
	if decoder == "" {
		decoder = buildCloseDecoder(t)
	}
	for _, pauseCaller := range []bool{false, true} {
		name := "direct"
		if pauseCaller {
			name = "caller-paused"
		}
		t.Run(name, func(t *testing.T) {
			if *closeDecoder == "" {
				runCloseChild(t, decoder)
				return
			}
			testCloseOwnership(t, pauseCaller)
		})
	}
}

func testCloseOwnership(t *testing.T, pauseCaller bool) {
	observed := observeClose(t)
	plain := `{"ok":true}`
	gz := gzipBytes(t, plain)
	body := &inFlightBody{Reader: bytes.NewReader(gz), started: make(chan struct{}), closed: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(body.release) }) }
	resumeCaller := make(chan struct{})
	var resumeOnce sync.Once
	resume := func() { resumeOnce.Do(func() { close(resumeCaller) }) }
	var workers sync.WaitGroup
	defer func() {
		release()
		resume()
		joined := make(chan struct{})
		go func() { workers.Wait(); close(joined) }()
		select {
		case <-joined:
		case <-time.After(3 * time.Second):
			t.Error("Read/Close workers did not exit after release")
		}
	}()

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
		data []byte
		err  error
	}
	readDone := make(chan readResult, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		buf := make([]byte, 16)
		n, err := resp.Body.Read(buf)
		readDone <- readResult{data: buf[:n], err: err}
	}()

	select {
	case <-body.started:
	case <-time.After(3 * time.Second):
		t.Fatal("read did not block on the gated body")
	}
	closeDone := make(chan error, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		trace.Log(context.Background(), "gzip-close", "start")
		err := resp.Body.Close()
		if pauseCaller {
			// Reproduce the old legal preemption before any post-Close observation.
			<-resumeCaller
		}
		trace.Log(context.Background(), "gzip-close", "returned")
		closeDone <- err
	}()
	select {
	case event := <-observed:
		t.Logf("%s; mutex caller=%s", event.transition, event.mutexCaller)
		// Read owns readSerial and has released mu. The runtime stack must
		// identify a direct mutex wait in Close, not (for example) a pool lock.
		if !strings.Contains(event.transition, `Running->Waiting Reason="sync"`) ||
			event.mutexCaller != "github.com/DevNewbie1826/krex/pkg/common/gzipclient.(*pooledReadCloser).Close" {
			t.Fatal("Close did not wait for the in-flight pooled Read")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runtime did not report Close waiting or returning")
	}
	select {
	case <-body.closed:
	default:
		t.Fatal("Close must close the underlying body before waiting for Read")
	}

	// Only an observed ownership wait releases Read, never underlying Close or
	// an eventual caller flag. The observer does not acquire readSerial itself.
	release()
	select {
	case r := <-readDone:
		// 작은 gzip 스트림은 한 번에 모두 버퍼링되어 데이터와 io.EOF가
		// 함께 반환될 수 있으므로, 데이터가 있으면 정상으로 간주합니다.
		if r.err != nil && r.err != io.EOF {
			t.Fatalf("read failed: %v", r.err)
		}
		if string(r.data) != plain {
			t.Fatalf("in-flight body mismatch: got=%q", r.data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read did not complete after release")
	}
	resume()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not return after the in-flight read completed")
	}

	select {
	case <-body.closed:
	default:
		t.Fatal("underlying response body was not closed")
	}

	// Pool identity is not guaranteed. A closed response must not affect a later active response.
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
	prefix := make([]byte, 1)
	if _, err := io.ReadFull(resp2.Body, prefix); err != nil {
		t.Fatalf("second response prefix: %v", err)
	}
	if n, err := resp.Body.Read(make([]byte, 1)); n != 0 || err != errReadClosed {
		t.Fatalf("old response read: n=%d err=%v", n, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("old response repeated close: %v", err)
	}
	if got := body.closes.Load(); got != 1 {
		t.Fatalf("underlying body closed %d times, want 1", got)
	}
	got, err := io.ReadAll(resp2.Body)
	if err != nil {
		t.Fatalf("second read failed: %v", err)
	}
	if string(prefix)+string(got) != plain2 {
		t.Fatalf("second body mismatch: got=%q", string(got))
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
