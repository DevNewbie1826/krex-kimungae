package common

import (
	"net/url"
	"strings"
	"testing"
)

func TestRedactedURL_MasksCredentialQueryValues(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		secrets []string
		kept    []string
	}{
		{
			name:    "access_token",
			raw:     "https://api.test/v1/ticker?access_token=abc123&market=KRW-BTC",
			secrets: []string{"abc123"},
			kept:    []string{"market=KRW-BTC"},
		},
		{
			name:    "api_key",
			raw:     "https://api.test/v1/orders?api_key=key-xyz&count=5",
			secrets: []string{"key-xyz"},
			kept:    []string{"count=5"},
		},
		{
			name:    "secret",
			raw:     "https://api.test/v1/private?client_secret=s3cr3t&nonce=1",
			secrets: []string{"s3cr3t"},
			kept:    []string{"nonce=1"},
		},
		{
			name:    "mixed case",
			raw:     "https://api.test/v1/private?API_KEY=xyz&ACCESS_TOKEN=abc&TS=1",
			secrets: []string{"xyz", "abc"},
			kept:    []string{"TS=1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.raw)
			if err != nil {
				t.Fatalf("url parse failed: %v", err)
			}
			got := redactedURL(u)
			for _, secret := range tc.secrets {
				if strings.Contains(got, secret) {
					t.Fatalf("credential leaked in redacted URL %q: %q", got, secret)
				}
			}
			if !strings.Contains(got, "[redacted]") {
				t.Fatalf("expected redaction marker in URL: %q", got)
			}
			for _, keep := range tc.kept {
				if !strings.Contains(got, keep) {
					t.Fatalf("non-credential query parameter lost in %q: %q", got, keep)
				}
			}
		})
	}
}

func TestRedactedURL_NoQueryOrNil_Passthrough(t *testing.T) {
	if got := redactedURL(nil); got != "" {
		t.Fatalf("nil URL should produce empty string, got=%q", got)
	}

	u, err := url.Parse("https://api.test/v1/ticker")
	if err != nil {
		t.Fatalf("url parse failed: %v", err)
	}
	if got := redactedURL(u); got != u.String() {
		t.Fatalf("URL without query changed: got=%q want=%q", got, u.String())
	}
}
