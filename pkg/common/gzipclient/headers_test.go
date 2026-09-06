package gzipclient

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"testing"
)

func TestRoundTrip_ResponseMetadata(t *testing.T) {
	data := gzipBytes(t, "payload")
	for _, tc := range []struct {
		name     string
		status   int
		encoding string
		length   int64
		wrapped  bool
	}{
		{"gzip", 200, "gzip", int64(len(data)), true},
		{"chunked", 200, "gzip", -1, true},
		{"no content", 204, "gzip", 0, false},
		{"empty", 200, "gzip", 0, false},
		{"plain", 200, "identity", int64(len(data)), false},
		{"case sensitive", 200, "GZip", int64(len(data)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := io.NopCloser(bytes.NewReader(data))
			original := &http.Response{StatusCode: tc.status, Body: body, ContentLength: tc.length,
				Header: http.Header{"Content-Encoding": {tc.encoding}, "Content-Length": {strconv.FormatInt(tc.length, 10)}, "X-Marker": {"kept"}}}
			wantHeader := original.Header.Clone()
			if tc.encoding == "gzip" {
				wantHeader.Del("Content-Encoding")
			}
			if tc.wrapped {
				wantHeader.Del("Content-Length")
			}
			transport := &gzipTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Accept-Encoding") != "br" {
					t.Errorf("caller encoding changed: %q", req.Header.Get("Accept-Encoding"))
				}
				return original, nil
			})}
			req, err := http.NewRequest(http.MethodGet, "http://api.test", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept-Encoding", "br")
			resp, err := transport.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp != original {
				t.Fatal("response identity changed")
			}
			if err := resp.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(resp.Header, wantHeader) {
				t.Fatalf("headers: got %v, want %v", resp.Header, wantHeader)
			}
			if resp.ContentLength != tc.length || resp.Uncompressed {
				t.Fatalf("metadata: ContentLength=%d Uncompressed=%v", resp.ContentLength, resp.Uncompressed)
			}
			if (resp.Body != body) != tc.wrapped {
				t.Fatalf("body wrapping: got %T", resp.Body)
			}
		})
	}
}

func TestRoundTrip_TransportErrorIdentity(t *testing.T) {
	want := errors.New("transport failed")
	transport := &gzipTransport{base: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, want })}
	req, err := http.NewRequest(http.MethodGet, "http://api.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(req)
	if resp != nil || err != want {
		t.Fatalf("RoundTrip: resp=%v err=%v", resp, err)
	}
}
