package gzipclient

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/klauspost/compress/gzip"
)

type contractBody struct {
	io.Reader
	readErr  error
	closeErr error
	reads    int
	closes   int
}

func (b *contractBody) Read(p []byte) (int, error) {
	b.reads++
	if b.readErr != nil {
		return 0, b.readErr
	}
	return b.Reader.Read(p)
}

func (b *contractBody) Close() error {
	b.closes++
	return b.closeErr
}

func TestRead_InitializationErrorsAreSticky(t *testing.T) {
	sourceErr := errors.New("source failed")
	for _, tc := range []struct {
		name    string
		data    string
		readErr error
		want    error
		text    string
		closes  int
	}{
		{"empty", "", nil, io.EOF, "EOF", 0},
		{"peek failure", "", sourceErr, sourceErr, "응답 바디 확인 실패: source failed", 1},
		{"invalid gzip", "not a gzip stream", nil, gzip.ErrHeader, "gzip reader 초기화 실패: gzip: invalid header", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &contractBody{Reader: strings.NewReader(tc.data), readErr: tc.readErr, closeErr: errors.New("close failed")}
			p := &pooledReadCloser{body: body, gz: gzPool.Get().(*gzip.Reader)}
			defer func() {
				if err := p.Close(); err != nil {
					t.Errorf("cleanup close: %v", err)
				}
			}()
			buf := make([]byte, 16)
			n, first := p.Read(buf)
			if n != 0 || !errors.Is(first, tc.want) || first.Error() != tc.text {
				t.Fatalf("first read: n=%d err=%v", n, first)
			}
			reads := body.reads
			n, second := p.Read(buf)
			if n != 0 || second != first || body.reads != reads {
				t.Fatalf("sticky read: n=%d err=%v reads=%d (was %d)", n, second, body.reads, reads)
			}
			if body.closes != tc.closes {
				t.Fatalf("initialization closes=%d, want %d", body.closes, tc.closes)
			}
			if err := p.Close(); err != nil {
				t.Fatalf("Close must return nil: %v", err)
			}
			if body.closes != 1 {
				t.Fatalf("body closes=%d, want 1", body.closes)
			}
			if n, err := p.Read(buf); n != 0 || err != errReadClosed {
				t.Fatalf("closed read: n=%d err=%v", n, err)
			}
		})
	}
}

func TestClose_BeforeRead_DoesNotInitializeOrPropagateCloseError(t *testing.T) {
	body := &contractBody{Reader: strings.NewReader("not gzip"), closeErr: errors.New("close failed")}
	p := &pooledReadCloser{body: body, gz: gzPool.Get().(*gzip.Reader)}
	for range 2 {
		if err := p.Close(); err != nil {
			t.Fatalf("Close must return nil: %v", err)
		}
	}
	if body.reads != 0 || body.closes != 1 {
		t.Fatalf("body reads=%d closes=%d", body.reads, body.closes)
	}
	if n, err := p.Read(make([]byte, 1)); n != 0 || err != errReadClosed || err.Error() != "닫힌 응답 바디에서 Read 호출" {
		t.Fatalf("closed read: n=%d err=%v", n, err)
	}
}
