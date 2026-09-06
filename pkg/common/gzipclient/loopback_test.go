package gzipclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestNew_LoopbackDelayedGzip(t *testing.T) {
	for _, closeUnread := range []bool{false, true} {
		name := "read after headers"
		if closeUnread {
			name = "close before body"
		}
		t.Run(name, func(t *testing.T) {
			payload := `{"delayed":true}`
			compressed := gzipBytes(t, payload)
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			handlerDone := make(chan error, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept-Encoding") != "gzip" {
					t.Errorf("Accept-Encoding=%q", r.Header.Get("Accept-Encoding"))
				}
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("X-Delayed", "yes")
				w.WriteHeader(http.StatusOK)
				if err := http.NewResponseController(w).Flush(); err != nil {
					handlerDone <- err
					return
				}
				select {
				case <-release:
					_, err := w.Write(compressed)
					handlerDone <- err
				case <-r.Context().Done():
					handlerDone <- nil
				}
			}))
			defer server.Close()
			defer unblock()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			base := server.Client()
			client := New(base)
			defer client.Transport.(*gzipTransport).base.(*http.Transport).CloseIdleConnections()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("Do must return before body release: %v", err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					t.Errorf("cleanup close: %v", err)
				}
			}()
			if resp.Header.Get("X-Delayed") != "yes" || resp.Header.Get("Content-Encoding") != "" || resp.Header.Get("Content-Length") != "" {
				t.Fatalf("headers=%v", resp.Header)
			}
			if resp.ContentLength != -1 || resp.Uncompressed {
				t.Fatalf("length=%d uncompressed=%v", resp.ContentLength, resp.Uncompressed)
			}
			if closeUnread {
				if err := resp.Body.Close(); err != nil {
					t.Fatal(err)
				}
				if n, err := resp.Body.Read(make([]byte, 1)); n != 0 || err != errReadClosed {
					t.Fatalf("closed read: n=%d err=%v", n, err)
				}
			} else {
				unblock()
				got, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != payload {
					t.Fatalf("payload=%q", got)
				}
			}
			select {
			case err := <-handlerDone:
				if err != nil {
					t.Fatalf("handler: %v", err)
				}
			case <-ctx.Done():
				t.Fatalf("handler did not finish: %v", ctx.Err())
			}
		})
	}
}
