package gzipclient

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"
)

func TestCloseIdleConnectionsDropsIdleSockets(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		name := "h1"
		if h2 {
			name = "h2"
		}
		t.Run(name, func(t *testing.T) {
			var opened atomic.Int32
			closedEvent := make(chan struct{}, 16)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if h2 && r.ProtoMajor != 2 {
					http.Error(w, "want h2", http.StatusBadRequest)
					return
				}
				_, _ = io.WriteString(w, "ok")
			}))
			srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				switch state {
				case http.StateNew:
					opened.Add(1)
				case http.StateClosed:
					select {
					case closedEvent <- struct{}{}:
					default:
					}
				}
			}
			srv.EnableHTTP2 = h2
			srv.StartTLS()
			defer srv.Close()

			client := New(srv.Client())

			call := func() (bool, error) {
				var reused bool
				trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
					reused = info.Reused
				}}
				req, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace), http.MethodGet, srv.URL, nil)
				if err != nil {
					return false, err
				}
				resp, err := client.Do(req)
				if err != nil {
					return false, err
				}
				defer resp.Body.Close()
				if (resp.ProtoMajor == 2) != h2 {
					return reused, errors.New("unexpected protocol")
				}
				_, err = io.Copy(io.Discard, resp.Body)
				return reused, err
			}

			reused, err := call()
			if err != nil {
				t.Fatalf("first request: %v", err)
			}
			if reused {
				t.Fatal("first request unexpectedly reused a connection")
			}
			before := opened.Load()
			if before == 0 {
				t.Fatal("expected at least one server connection")
			}

			client.CloseIdleConnections()

			reused, err = call()
			if err != nil {
				t.Fatalf("second request: %v", err)
			}
			if reused {
				t.Fatal("CloseIdleConnections left an idle socket reusable")
			}
			if opened.Load() <= before {
				t.Fatalf("expected a new server connection after CloseIdleConnections, before=%d after=%d", before, opened.Load())
			}

			select {
			case <-closedEvent:
			case <-time.After(5 * time.Second):
				t.Fatal("previous idle socket was not closed")
			}
		})
	}
}

func TestCloseIdleConnectionsPreservesActiveRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	client := New(srv.Client())
	done := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		if err != nil {
			done <- err
			return
		}
		resp, err := client.Do(req)
		if err == nil {
			_, err = io.Copy(io.Discard, resp.Body)
			err = errors.Join(err, resp.Body.Close())
		}
		done <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("active request did not start")
	}

	client.CloseIdleConnections()
	close(release)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("active request failed after CloseIdleConnections: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("active request did not complete")
	}
}
