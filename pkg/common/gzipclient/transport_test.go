package gzipclient

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"testing"
	"time"
)

func TestNew_TransportPolicy(t *testing.T) {
	base := &http.Client{Transport: &http.Transport{}}
	c := New(base)

	gt, ok := c.Transport.(*gzipTransport)
	if !ok {
		t.Fatalf("transport type mismatch: %T", c.Transport)
	}

	tr, ok := gt.base.(*http.Transport)
	if !ok {
		t.Fatalf("base transport type mismatch: %T", gt.base)
	}
	if !tr.DisableCompression {
		t.Fatal("expected DisableCompression=true")
	}
	if tr.MaxIdleConnsPerHost < 100 {
		t.Fatalf("expected MaxIdleConnsPerHost >= 100, got=%d", tr.MaxIdleConnsPerHost)
	}
}

func TestNew_CopiesClientAndTransportSettings(t *testing.T) {
	for _, limit := range []int{0, 64, 128} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			redirectErr := errors.New("redirect stopped")
			redirect := func(*http.Request, []*http.Request) error { return redirectErr }
			original := &http.Transport{MaxIdleConnsPerHost: limit, MaxIdleConns: 37, MaxConnsPerHost: 19,
				IdleConnTimeout: 23 * time.Second, ResponseHeaderTimeout: 11 * time.Second, TLSHandshakeTimeout: 7 * time.Second}
			base := &http.Client{Transport: original, Timeout: 5 * time.Second, Jar: jar, CheckRedirect: redirect}
			client := New(base)
			cloned := client.Transport.(*gzipTransport).base.(*http.Transport)
			if client == base || cloned == original {
				t.Fatal("client and transport must be copied")
			}
			if base.Transport != original || original.DisableCompression || original.MaxIdleConnsPerHost != limit {
				t.Fatal("original transport mutated")
			}
			if client.Timeout != base.Timeout || client.Jar != jar || client.CheckRedirect(nil, nil) != redirectErr {
				t.Fatal("client settings were not copied")
			}
			if base.Timeout != 5*time.Second || base.Jar != jar || base.CheckRedirect(nil, nil) != redirectErr {
				t.Fatal("base client mutated")
			}
			if !cloned.DisableCompression || cloned.MaxIdleConnsPerHost != max(100, limit) {
				t.Fatalf("compression=%v idle limit=%d", cloned.DisableCompression, cloned.MaxIdleConnsPerHost)
			}
			for _, tr := range []*http.Transport{original, cloned} {
				if tr.MaxIdleConns != 37 || tr.MaxConnsPerHost != 19 || tr.IdleConnTimeout != 23*time.Second || tr.ResponseHeaderTimeout != 11*time.Second || tr.TLSHandshakeTimeout != 7*time.Second {
					t.Fatal("transport settings changed")
				}
			}
		})
	}
}

func TestNew_NilAndCustomTransport(t *testing.T) {
	for _, base := range []*http.Client{nil, {}} {
		client := New(base)
		tr := client.Transport.(*gzipTransport).base.(*http.Transport)
		if tr == http.DefaultTransport || !tr.DisableCompression || tr.MaxIdleConnsPerHost != 100 {
			t.Fatal("default transport must be cloned and configured")
		}
		if base != nil && base.Transport != nil {
			t.Fatal("base client transport mutated")
		}
	}
	custom := &gzipTransport{base: http.DefaultTransport}
	base := &http.Client{Transport: custom}
	if New(base).Transport.(*gzipTransport).base != custom || base.Transport != custom {
		t.Fatal("custom RoundTripper must be retained")
	}
}
func TestHTTP2HealthCheckTimeoutsPreserveCallerValues(t *testing.T) {
	send := 7 * time.Second
	ping := 3 * time.Second
	tr := &http.Transport{
		HTTP2: &http.HTTP2Config{
			SendPingTimeout: send,
			PingTimeout:     ping,
		},
	}
	client := New(&http.Client{Transport: tr})
	gt, ok := client.Transport.(*gzipTransport)
	if !ok {
		t.Fatalf("transport type: %T", client.Transport)
	}
	cloned, ok := gt.base.(*http.Transport)
	if !ok {
		t.Fatalf("base transport type: %T", gt.base)
	}
	if cloned == tr {
		t.Fatal("transport was not cloned")
	}
	if tr.HTTP2 == nil || tr.HTTP2.SendPingTimeout != send || tr.HTTP2.PingTimeout != ping {
		t.Fatal("original transport HTTP/2 config was mutated")
	}
	if cloned.HTTP2 == nil {
		t.Fatal("cloned HTTP/2 config missing")
	}
	if cloned.HTTP2.SendPingTimeout != send {
		t.Fatalf("SendPingTimeout=%v want=%v", cloned.HTTP2.SendPingTimeout, send)
	}
	if cloned.HTTP2.PingTimeout != ping {
		t.Fatalf("PingTimeout=%v want=%v", cloned.HTTP2.PingTimeout, ping)
	}
}
