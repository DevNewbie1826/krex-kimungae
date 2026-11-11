package gzipclient

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func setTestHTTP2PingTimeouts(t *testing.T) {
	t.Helper()
	prevSend, prevPing := defaultHTTP2SendPingTimeout, defaultHTTP2PingTimeout
	defaultHTTP2SendPingTimeout = time.Second
	defaultHTTP2PingTimeout = time.Second
	t.Cleanup(func() {
		defaultHTTP2SendPingTimeout = prevSend
		defaultHTTP2PingTimeout = prevPing
	})
}

func h2TLSConfigFromServer(t *testing.T, srv *httptest.Server) *tls.Config {
	t.Helper()
	tr, ok := srv.Client().Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil {
		t.Fatal("test server TLS config unavailable")
	}
	return tr.TLSClientConfig.Clone()
}

func TestH2HealthCheckRecoversAfterBlackhole(t *testing.T) {
	setTestHTTP2PingTimeouts(t)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			http.Error(w, "want h2", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	rl, err := newBlackholeRelay(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer rl.Close()

	client := New(&http.Client{Transport: &http.Transport{
		TLSClientConfig:   h2TLSConfigFromServer(t, srv),
		ForceAttemptHTTP2: true,
	}})

	call := func(timeout time.Duration) error {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+rl.ln.Addr().String(), nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if string(body) != "ok" {
			return errors.New("unexpected response body")
		}
		return nil
	}

	if err := call(5 * time.Second); err != nil {
		t.Fatalf("warmup failed: %v", err)
	}

	rl.freezeExisting()

	deadline := time.Now().Add(12 * time.Second)
	recovered := false
	for time.Now().Before(deadline) {
		if err := call(4 * time.Second); err == nil {
			recovered = true
			break
		}
	}
	if !recovered {
		t.Fatal("request did not recover on a new connection after blackhole")
	}
	if rl.accepted.Load() < 2 {
		t.Fatalf("expected recovery on a new TCP connection, accepted=%d", rl.accepted.Load())
	}
}

func TestH2HealthySlowResponseSurvivesHealthChecks(t *testing.T) {
	setTestHTTP2PingTimeouts(t)

	first := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			http.Error(w, "want h2", http.StatusBadRequest)
			return
		}
		select {
		case <-first:
		default:
			close(first)
			<-release
		}
		_, _ = io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	client := New(srv.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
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
	case <-first:
	case <-ctx.Done():
		close(release)
		t.Fatalf("server did not receive request: %v", ctx.Err())
	}

	// Defined observation interval: server withholds response body while still
	// acknowledging HTTP/2 PINGs. This is not a synchronization sleep.
	timer := time.NewTimer(2500 * time.Millisecond)
	defer timer.Stop()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("healthy slow response ended prematurely: %v", err)
	case <-timer.C:
		close(release)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("healthy slow response failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("healthy slow response timed out: %v", ctx.Err())
	}
}
