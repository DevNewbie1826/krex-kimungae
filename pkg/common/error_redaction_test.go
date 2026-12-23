package common

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSend_RedactsSensitiveQueryValuesInURLError(t *testing.T) {
	sentinel := errors.New("transport sentinel")
	const rawURL = "https://api.test/x?timestamp=1&recvWindow=5000&signature=SECRET&access_token=TOK&symbol=BTCUSDT"

	client := &BaseClient{
		HttpClient: newHTTPClient(func(req *http.Request) (*http.Response, error) {
			return nil, sentinel
		}),
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatalf("request create failed: %v", err)
	}

	err = client.send(req, nil)
	if err == nil {
		t.Fatal("send returned nil error")
	}

	got := err.Error()
	for _, secret := range []string{"SECRET", "TOK"} {
		if strings.Contains(got, secret) {
			t.Fatalf("error leaked sensitive value %q: %s", secret, got)
		}
	}

	const wantQuery = "timestamp=1&recvWindow=5000&signature=[redacted]&access_token=[redacted]&symbol=BTCUSDT"
	if !strings.Contains(got, wantQuery) {
		t.Fatalf("error missing redacted query in original order:\n got: %s\nwant: %s", got, wantQuery)
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is(err, sentinel) = false; err=%v", err)
	}

	var ue *url.Error
	if !errors.As(err, &ue) {
		t.Fatalf("errors.As(err, *url.Error) = false; err=%T", err)
	}
	if ue.Err != sentinel {
		t.Fatalf("url.Error.Err changed: got %v, want %v", ue.Err, sentinel)
	}
	if strings.Contains(ue.URL, "SECRET") || !strings.Contains(ue.URL, "signature=[redacted]") {
		t.Fatalf("url.Error.URL was not redacted: %q", ue.URL)
	}
}

func TestRedactedErrorURL_MasksSignatureAndCredentialKeys(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "signature case-insensitive",
			raw:  "https://api.test/x?SIGNATURE=abc&symbol=BTCUSDT",
			want: "https://api.test/x?SIGNATURE=[redacted]&symbol=BTCUSDT",
		},
		{
			name: "token secret key",
			raw:  "https://api.test/x?api_key=k&client_secret=s&refresh_token=t&keep=1",
			want: "https://api.test/x?api_key=[redacted]&client_secret=[redacted]&refresh_token=[redacted]&keep=1",
		},
		{
			name: "no query passthrough",
			raw:  "https://api.test/x",
			want: "https://api.test/x",
		},
		{
			name: "fragment preserved",
			raw:  "https://api.test/x?signature=abc#frag",
			want: "https://api.test/x?signature=[redacted]#frag",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactedErrorURL(tt.raw); got != tt.want {
				t.Fatalf("redactedErrorURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
