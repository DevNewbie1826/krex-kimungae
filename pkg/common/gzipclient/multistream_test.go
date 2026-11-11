package gzipclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/klauspost/compress/gzip"
)

// gzipMember는 FNAME 헤더를 가진 단일 gzip 멤버를 만듭니다.
func gzipMember(t *testing.T, plain, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Name = name
	if _, err := zw.Write([]byte(plain)); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	return buf.Bytes()
}

// fetchGzipBody는 실제 gzipclient 트랜스포트 경로로 gzip 바이트를 해제해 돌려줍니다.
func fetchGzipBody(t *testing.T, data []byte) ([]byte, error) {
	t.Helper()
	base := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		res := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(bytes.NewReader(data)),
			ContentLength: int64(len(data)),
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
	return io.ReadAll(resp.Body)
}

// TestRoundTrip_MultiMemberGzip은 RFC 1952가 허용하는 멀티멤버 gzip 처리를 고정합니다.
// krex는 Multistream을 끄지 않으므로(기본값 true) 두 멤버의 데이터가 이어져 나와야 하고,
// 두 번째 멤버가 헤더 문자열 중간에서 잘린 경우에는 조용히 첫 멤버만 돌려주지 않고
// 에러를 반환해야 합니다(klauspost/compress v1.20.4에서 고쳐진 동작).
func TestRoundTrip_MultiMemberGzip(t *testing.T) {
	first := `{"market":"KRW-BTC","price":1}`
	second := `{"market":"KRW-ETH","price":2}`

	t.Run("complete members are concatenated", func(t *testing.T) {
		data := append(gzipBytes(t, first), gzipBytes(t, second)...)
		body, err := fetchGzipBody(t, data)
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		if got := string(body); got != first+second {
			t.Fatalf("body mismatch: got=%q want=%q", got, first+second)
		}
	})

	t.Run("second member cut in FNAME is an error", func(t *testing.T) {
		const name = "two"
		member := gzipMember(t, second, name)
		// 고정 헤더 10바이트 뒤에 FNAME("two\0")이 이어집니다. NUL 종료 바이트를
		// 포함하지 않게 잘라 두 번째 멤버가 FNAME 문자열 중간에서 끊긴 상태를 만듭니다.
		const fnameFlag = 0x08
		if member[3]&fnameFlag == 0 {
			t.Fatal("fixture has no FNAME flag")
		}
		cut := 10 + len(name)
		if cut >= len(member) {
			t.Fatalf("fixture too short: %d", len(member))
		}
		data := append(gzipBytes(t, first), member[:cut]...)

		body, err := fetchGzipBody(t, data)
		if err == nil {
			t.Fatalf("truncated second member returned nil error; body=%q", body)
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err=%v want io.ErrUnexpectedEOF", err)
		}
	})
}
