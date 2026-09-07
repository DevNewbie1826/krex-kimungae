package gzipclient

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/klauspost/compress/gzip"
)

// The error deliberately owns the source, exercising reference detachment through
// error interfaces as well as bufio's Reader interface.
type perfGzipSourceError struct{ body *contractBody }

func (*perfGzipSourceError) Error() string { return "source error" }

func (e *perfGzipSourceError) Read([]byte) (int, error) { return 0, e }

// Inspect the actual resources held by this response, never a subsequent Pool.Get.
// Pointer/interface/struct edges cover bufio, gzip, flate and our source errors.
func perfGzipRetains(v reflect.Value, source uintptr, seen map[uintptr]bool) bool {
	switch v.Kind() {
	case reflect.Interface:
		return !v.IsNil() && perfGzipRetains(v.Elem(), source, seen)
	case reflect.Pointer:
		if v.IsNil() {
			return false
		}
		ptr := v.Pointer()
		if ptr == source {
			return true
		}
		if seen[ptr] {
			return false
		}
		seen[ptr] = true
		return perfGzipRetains(v.Elem(), source, seen)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if perfGzipRetains(v.Field(i), source, seen) {
				return true
			}
		}
	}
	return false
}

func TestPerfGzipCloseDetachesResources(t *testing.T) {
	_, zipped := perfGzipData(t, 256<<10)
	corrupt := bytes.Clone(zipped)
	corrupt[len(corrupt)-8] ^= 1
	for _, tc := range []struct {
		name string
		data []byte
		read bool
		full bool
		want error
	}{
		{"unread", zipped, false, false, nil},
		{"empty", nil, true, true, io.EOF},
		{"peek-error", nil, true, true, nil},
		{"malformed", []byte("not a gzip stream"), true, true, gzip.ErrHeader},
		{"truncated-header", []byte{0x1f}, true, true, io.ErrUnexpectedEOF},
		{"full", zipped, true, true, io.EOF},
		{"partial", zipped, true, false, nil},
		{"checksum", corrupt, true, true, gzip.ErrChecksum},
		{"inflate-error", zipped[:20], true, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &contractBody{Reader: bytes.NewReader(tc.data)}
			want := tc.want
			if tc.name == "peek-error" {
				source.readErr = &perfGzipSourceError{body: source}
				want = source.readErr
			}
			if tc.name == "inflate-error" {
				sourceErr := &perfGzipSourceError{body: source}
				source.Reader = io.MultiReader(source.Reader, sourceErr)
				want = sourceErr
			}
			transport := &gzipTransport{base: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, ContentLength: -1, Body: source,
					Header: http.Header{"Content-Encoding": {"gzip"}}}, nil
			})}
			res, err := transport.RoundTrip(&http.Request{Header: make(http.Header)})
			if err != nil {
				t.Fatal(err)
			}
			p := res.Body.(*pooledReadCloser)
			defer p.Close()
			if p.gz != nil || p.input != nil {
				t.Fatal("RoundTrip checked out decompression resources")
			}
			scratch := make([]byte, 4096)
			if tc.read {
				for {
					_, err = p.Read(scratch)
					if err != nil || !tc.full {
						break
					}
				}
				if !errors.Is(err, want) {
					t.Fatalf("Read error=%v, want %v", err, want)
				}
				if err != nil {
					reads := source.reads
					if n, again := p.Read(scratch); n != 0 || again != err || source.reads != reads {
						t.Fatalf("error not sticky: n=%d err=%v reads=%d (was %d)", n, again, source.reads, reads)
					}
				}
			}
			input, gz := p.input, p.gz
			sourcePtr := reflect.ValueOf(source).Pointer()
			if input != nil && !perfGzipRetains(reflect.ValueOf(input), sourcePtr, make(map[uintptr]bool)) {
				t.Fatal("test did not observe the attached source before Close")
			}
			reads := source.reads
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			if source.reads != reads || source.closes != 1 {
				t.Fatalf("Close read or reclosed source: reads=%d/%d closes=%d", source.reads, reads, source.closes)
			}
			if p.body != nil || p.gz != nil || p.input != nil || p.err != nil {
				t.Fatal("closed wrapper retained response resources")
			}
			for name, resource := range map[string]any{"input": input, "gzip": gz} {
				if perfGzipRetains(reflect.ValueOf(resource), sourcePtr, make(map[uintptr]bool)) {
					t.Errorf("%s retained the old source after Close", name)
				}
			}
			if input != nil && (input.Buffered() != 0 || !reflect.ValueOf(input).Elem().FieldByName("rd").IsNil()) {
				t.Fatal("returned input buffer retained data or a reader")
			}
			for range 2 {
				if err := p.Close(); err != nil {
					t.Fatal(err)
				}
				if n, err := p.Read(scratch); n != 0 || err != errReadClosed {
					t.Fatalf("old wrapper Read: %d, %v", n, err)
				}
			}
		})
	}
}

func TestPerfGzipOldWrappersCannotAffectActiveResponse(t *testing.T) {
	plain, zipped := perfGzipData(t, 16384)
	var old []io.ReadCloser
	// Multiple retained wrappers exercise pool churn without requiring any pool
	// entry to survive GC or any later response to obtain a particular resource.
	for range 32 {
		f := perfGzipSetup(zipped, true)
		active := f.open(t)
		prefix := make([]byte, 7)
		if _, err := io.ReadFull(active, prefix); err != nil {
			t.Fatal(err)
		}
		for _, closed := range old {
			if active == closed {
				t.Fatal("an exposed wrapper was reused")
			}
			if n, err := closed.Read(prefix[:0]); n != 0 || err != errReadClosed {
				t.Fatalf("old Read: %d, %v", n, err)
			}
			if err := closed.Close(); err != nil {
				t.Fatal(err)
			}
		}
		rest, err := io.ReadAll(active)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(append(prefix, rest...), plain) {
			t.Fatal("old wrapper corrupted active response")
		}
		if err := active.Close(); err != nil {
			t.Fatal(err)
		}
		if f.body.closes != 1 {
			t.Fatalf("source closed %d times", f.body.closes)
		}
		old = append(old, active)
	}
}
