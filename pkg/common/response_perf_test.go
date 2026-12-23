package common

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/common/gzipclient"
)

type perfResponseResult struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
	Size   string `json:"size"`
}

type perfResponseTransport func(*http.Request) (*http.Response, error)

func (f perfResponseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func perfResponsePayload(rows int) string {
	row := `{"symbol":"BTC-USDT","price":"67234.12000000","size":"0.00125000"}`
	return "[" + strings.TrimSuffix(strings.Repeat(row+",", rows), ",") + "]"
}

func perfResponseClient(payload string, length int64, debug, compressed bool) *BaseClient {
	client := &http.Client{Transport: perfResponseTransport(func(*http.Request) (*http.Response, error) {
		header := make(http.Header)
		if compressed {
			header.Set("Content-Encoding", "gzip")
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: header,
			ContentLength: length, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	if compressed {
		client = gzipclient.New(client)
	}
	c := &BaseClient{BaseUrl: "https://api.test", HttpClient: client, debugBodyPreviewSize: 2048}
	if debug {
		c.debugWriter = io.Discard
	}
	return c
}

func perfResponseGzip(tb testing.TB, payload string) string {
	tb.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := io.WriteString(w, payload); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.String()
}

func TestPerfResponseLengthIsOnlyHint(t *testing.T) {
	for _, rows := range []int{1, 128, 4096} {
		payload := perfResponsePayload(rows)
		for _, length := range []int64{-1, 0, 1, 512, int64(len(payload)), int64(len(payload) + 8192), math.MaxInt64} {
			for _, debug := range []bool{false, true} {
				t.Run(fmt.Sprintf("rows=%d/length=%d/debug=%t", rows, length, debug), func(t *testing.T) {
					// Given a transport whose body need not agree with its length.
					client := perfResponseClient(payload, length, debug, false)
					var out []perfResponseResult
					// When
					err := client.DoQuery(context.Background(), http.MethodGet, false, "/orders", nil, &out)
					// Then every record, including the final one, was decoded.
					if err != nil || len(out) != rows {
						t.Fatalf("rows=%d err=%v", len(out), err)
					}
					if out[rows-1].Symbol != "BTC-USDT" || out[rows-1].Size != "0.00125000" {
						t.Fatal(out[rows-1])
					}
				})
			}
		}
	}
}

type perfResponseObservedBody struct {
	data               string
	terminal           error
	positiveError      bool
	reads, closes, eof int
	firstRead          int
}

func (r *perfResponseObservedBody) Read(p []byte) (int, error) {
	r.reads++
	if r.reads == 1 {
		r.firstRead = len(p)
	}
	if r.data != "" {
		n := copy(p, r.data)
		r.data = r.data[n:]
		if r.data == "" && r.positiveError {
			return n, r.terminal
		}
		return n, nil
	}
	r.eof++
	return 0, r.terminal
}

func (r *perfResponseObservedBody) Close() error {
	r.closes++
	return errors.New("ignored close error")
}

func TestPerfResponseFullReadBarrier(t *testing.T) {
	readErr := errors.New("interrupted after complete JSON")
	for _, debug := range []bool{false, true} {
		for _, positive := range []bool{false, true} {
			for _, terminal := range []error{readErr, io.EOF} {
				t.Run(fmt.Sprintf("debug=%t/positive=%t/terminal=%v", debug, positive, terminal), func(t *testing.T) {
					// Given a complete first JSON value plus a long suffix, and a lying length.
					body := &perfResponseObservedBody{data: `{"symbol":"changed"}` + strings.Repeat(" ", 32768), terminal: terminal, positiveError: positive}
					client := perfResponseClient("", 1024, debug, false)
					client.HttpClient.Transport = perfResponseTransport(func(*http.Request) (*http.Response, error) {
						return &http.Response{StatusCode: 200, Header: make(http.Header), ContentLength: 1024, Body: body}, nil
					})
					client.ErrorDecoder = func(io.Reader, int) (bool, error) { t.Fatal("fallback must not run"); return false, nil }
					out := perfResponseResult{Symbol: "original"}
					// When
					err := client.DoQuery(context.Background(), http.MethodGet, false, "/orders", nil, &out)
					// Then a read failure never mutates result; EOF still causes the extra drain.
					if terminal == readErr {
						if !errors.Is(err, readErr) || out.Symbol != "original" {
							t.Fatalf("out=%+v err=%v", out, err)
						}
					} else {
						wantEOF := 2
						if positive {
							wantEOF = 1
						}
						if err != nil || out.Symbol != "changed" || body.eof != wantEOF {
							t.Fatalf("out=%+v err=%v eof=%d", out, err, body.eof)
						}
					}
					if body.data != "" || body.closes != 1 {
						t.Fatalf("remaining=%d closes=%d", len(body.data), body.closes)
					}
				})
			}
		}
	}
}

func TestPerfResponseFallbackReaderLifetime(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug=%t", debug), func(t *testing.T) {
			// Given fallback retains an unread reader after a partially mutating Decode.
			payload := `{"symbol":"first","price":123,"tail":"` + strings.Repeat("z", 8192) + `"}`
			client := perfResponseClient(payload, int64(len(payload)), debug, false)
			var retained io.Reader
			var out perfResponseResult
			businessErr := errors.New("business error")
			client.ErrorDecoder = func(r io.Reader, status int) (bool, error) {
				if status != 200 || out.Symbol != "first" {
					t.Fatalf("status=%d out=%+v", status, out)
				}
				retained = r
				return true, businessErr
			}
			// When the response completes and later requests allocate other response bodies.
			if err := client.DoQuery(context.Background(), http.MethodGet, false, "/orders", nil, &out); !errors.Is(err, businessErr) {
				t.Fatal(err)
			}
			other := perfResponseClient(perfResponsePayload(128), int64(len(payload)), debug, false)
			for range 4 {
				var next []perfResponseResult
				if err := other.DoQuery(context.Background(), http.MethodGet, false, "/orders", nil, &next); err != nil {
					t.Fatal(err)
				}
			}
			// Then the original full body remains readable after send and cleanup.
			if retained == nil {
				t.Fatal("missing fallback")
			}
			got, err := io.ReadAll(retained)
			if err != nil || string(got) != payload {
				t.Fatalf("retained bytes=%d err=%v", len(got), err)
			}
		})
	}
}

func TestPerfResponsePublicHTTPGzip(t *testing.T) {
	payload := perfResponsePayload(512)
	zipped := perfResponseGzip(t, payload)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Length", strconv.Itoa(len(zipped)))
			if _, err := io.WriteString(w, zipped); err != nil {
				t.Error(err)
			}
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if _, err := io.WriteString(w, payload); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	for _, path := range []string{"/plain", "/gzip"} {
		for _, debug := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/debug=%t", path, debug), func(t *testing.T) {
				// Given the public constructor and real HTTP transport.
				client := NewClient(server.URL, "", "", "", nil, nil)
				t.Cleanup(client.HttpClient.CloseIdleConnections)
				if debug {
					client.debugWriter = io.Discard
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				var out []perfResponseResult
				// When
				err := client.DoQuery(ctx, http.MethodGet, false, path, nil, &out)
				// Then compressed length was not used as an uncompressed read limit.
				if err != nil || len(out) != 512 {
					t.Fatalf("rows=%d err=%v", len(out), err)
				}
			})
		}
	}
}

var perfResponseSink []perfResponseResult

func TestPerfResponseOversizedHintResources(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug=%t", debug), func(t *testing.T) {
			// Given a tiny response with an untrusted, enormous length hint.
			body := &perfResponseObservedBody{data: perfResponsePayload(1), terminal: io.EOF}
			client := perfResponseClient("", math.MaxInt64, debug, false)
			client.HttpClient.Transport = perfResponseTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), ContentLength: math.MaxInt64, Body: body}, nil
			})
			var out []perfResponseResult
			// When
			err := client.DoQuery(context.Background(), http.MethodGet, false, "/orders", nil, &out)
			// Then the body is fully consumed without tens of KiB of speculative
			// read capacity. This allows headroom over the existing 512 bytes.
			if err != nil || len(out) != 1 || body.eof != 2 || body.closes != 1 {
				t.Fatalf("rows=%d err=%v eof=%d closes=%d", len(out), err, body.eof, body.closes)
			}
			if body.firstRead > 4096 {
				t.Fatalf("speculative first-read capacity=%d exceeds 4096 bytes for a tiny body", body.firstRead)
			}
		})
	}
}

func BenchmarkPerfResponseSend(b *testing.B) {
	for _, rows := range []int{1, 128, 4096} {
		payload := perfResponsePayload(rows)
		zipped := perfResponseGzip(b, payload)
		for _, tc := range []struct {
			name, body string
			length     int64
			gzip       bool
		}{
			{"known", payload, int64(len(payload)), false},
			{"unknown", payload, -1, false},
			{"zero", payload, 0, false},
			{"underreported", payload, 1024, false},
			{"overreported", payload, math.MaxInt64, false},
			{"gzip", zipped, int64(len(zipped)), true},
		} {
			for _, debug := range []bool{false, true} {
				b.Run(fmt.Sprintf("rows=%d/%s/debug=%t", rows, tc.name, debug), func(b *testing.B) {
					client := perfResponseClient(tc.body, tc.length, debug, tc.gzip)
					req, err := http.NewRequest(http.MethodGet, "https://api.test/orders", nil)
					if err != nil {
						b.Fatal(err)
					}
					b.ReportAllocs()
					b.SetBytes(int64(len(payload)))
					b.ResetTimer()
					for range b.N {
						var out []perfResponseResult
						if err := client.send(req, &out); err != nil {
							b.Fatal(err)
						}
						perfResponseSink = out
					}
				})
			}
		}
	}
}

func perfResponsePayloadSized(target int) string {
	row := `{"symbol":"BTC-USDT","price":"67234.12000000","size":"0.00125000"}`
	if target <= len("[]") {
		return "[]"
	}
	rows := 1
	for {
		payload := "[" + strings.TrimSuffix(strings.Repeat(row+",", rows), ",") + "]"
		if len(payload) >= target || rows > target {
			return payload
		}
		rows++
	}
}

func BenchmarkPerfResponseSendSized(b *testing.B) {
	for _, shape := range []struct {
		name   string
		target int
	}{
		{"661B", 661},
		{"13KB", 13 * 1024},
		{"165KB", 165 * 1024},
	} {
		payload := perfResponsePayloadSized(shape.target)
		for _, tc := range []struct {
			name  string
			debug bool
		}{
			{"plain", false},
			{"debug", true},
		} {
			b.Run(fmt.Sprintf("%s/%s", shape.name, tc.name), func(b *testing.B) {
				client := perfResponseClient(payload, int64(len(payload)), tc.debug, false)
				req, err := http.NewRequest(http.MethodGet, "https://api.test/orders", nil)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.SetBytes(int64(len(payload)))
				for b.Loop() {
					var out []perfResponseResult
					if err := client.send(req, &out); err != nil {
						b.Fatal(err)
					}
					perfResponseSink = out
				}
			})
		}
	}
}
