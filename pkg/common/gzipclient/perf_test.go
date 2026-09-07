package gzipclient

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/klauspost/compress/gzip"
)

// Own fixtures keep these measurements independent of legacy benchmark helpers.
type perfGzipBody struct {
	bytes.Reader
	reads, closes int
}

func (b *perfGzipBody) Read(p []byte) (int, error) {
	b.reads++
	return b.Reader.Read(p)
}

func (b *perfGzipBody) Close() error { b.closes++; return nil }

func perfGzipData(tb testing.TB, size int) ([]byte, []byte) {
	tb.Helper()
	plain := make([]byte, size)
	// Deterministic, moderately compressible data; the large stream exceeds bufio's buffer.
	var x uint32 = 1
	for i := range plain {
		x = x*1664525 + 1013904223
		plain[i] = byte(x>>24) & 31
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(plain); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
	return plain, out.Bytes()
}

type perfGzipFixture struct {
	body      perfGzipBody
	response  http.Response
	request   http.Request
	transport gzipTransport
	encoding  []string
	data      []byte
}

func perfGzipSetup(data []byte, compressed bool) *perfGzipFixture {
	f := &perfGzipFixture{data: data, encoding: []string{"gzip"}}
	f.request.Header = http.Header{"Accept-Encoding": {"gzip"}}
	f.response = http.Response{StatusCode: http.StatusOK, Header: make(http.Header), ContentLength: -1}
	f.transport.base = roundTripFunc(func(*http.Request) (*http.Response, error) {
		f.body.Reader.Reset(f.data)
		f.body.reads, f.body.closes = 0, 0
		f.response.Body = &f.body
		if compressed {
			f.response.Header["Content-Encoding"] = f.encoding
		}
		return &f.response, nil
	})
	return f
}

func (f *perfGzipFixture) open(tb testing.TB) io.ReadCloser {
	tb.Helper()
	res, err := f.transport.RoundTrip(&f.request)
	if err != nil {
		tb.Fatal(err)
	}
	return res.Body
}

func perfGzipConsume(tb testing.TB, body io.ReadCloser, scratch []byte, partial bool) int {
	tb.Helper()
	total := 0
	for {
		n, err := body.Read(scratch)
		total += n
		if err != nil && err != io.EOF {
			tb.Fatal(err)
		}
		if partial || err == io.EOF {
			break
		}
	}
	if err := body.Close(); err != nil {
		tb.Fatal(err)
	}
	return total
}

func BenchmarkPerfGzip(b *testing.B) {
	for _, size := range []struct {
		name  string
		bytes int
	}{{"small", 256}, {"large", 256 << 10}} {
		plain, zipped := perfGzipData(b, size.bytes)
		for _, mode := range []string{"plain", "gzip", "unread", "partial"} {
			b.Run(size.name+"/"+mode, func(b *testing.B) {
				data := zipped
				if mode == "plain" {
					data = plain
				}
				f := perfGzipSetup(data, mode != "plain")
				scratch := make([]byte, 4096)
				// Warm the reusable resources outside the timed region.
				body := f.open(b)
				if mode == "unread" {
					if err := body.Close(); err != nil {
						b.Fatal(err)
					}
				} else {
					perfGzipConsume(b, body, scratch, mode == "partial")
				}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					body := f.open(b)
					if mode == "unread" {
						if err := body.Close(); err != nil {
							b.Fatal(err)
						}
					} else {
						n := perfGzipConsume(b, body, scratch, mode == "partial")
						if mode != "partial" && n != len(plain) {
							b.Fatalf("decoded %d bytes, want %d", n, len(plain))
						}
					}
				}
			})
		}
	}
}

func TestPerfGzipUnreadCheckout(t *testing.T) {
	_, data := perfGzipData(t, 256)
	f := perfGzipSetup(data, true)
	body := f.open(t)
	p := body.(*pooledReadCloser)
	if p.gz != nil {
		t.Error("unread response checked out a gzip reader")
	}
	if f.body.reads != 0 {
		t.Fatal("RoundTrip read the body")
	}
	for range 2 {
		if err := body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if f.body.reads != 0 || f.body.closes != 1 {
		t.Fatalf("reads=%d closes=%d", f.body.reads, f.body.closes)
	}
	if n, err := body.Read(make([]byte, 1)); n != 0 || err != errReadClosed {
		t.Fatalf("closed read: %d, %v", n, err)
	}
}
