package common

import (
	"net/http"
	"net/url"
	"testing"
)

func TestPreviewResponseBody_BoundsAndBinary(t *testing.T) {
	cases := []struct {
		name, body, contentType string
		limit                   int
		want                    string
	}{
		{"empty", "", "image/png", 2, ""},
		{"bounded", "abcd", "application/json", 2, "ab... (truncated)"},
		{"exact", "abcd", "text/plain", 4, "abcd"},
		{"zero", "abcd", "text/plain", 0, "abcd"},
		{"negative", "abcd", "text/plain", -1, "abcd"},
		{"oversize", "abcd", "text/plain", 8, "abcd"},
		{"byte boundary", "가나", "text/plain", 2, "\xea\xb0... (truncated)"},
		{"nul", "a\x00b", "text/plain", 4, "<binary content skipped>"},
		{"invalid utf8", "a\xff", "text/plain", 4, "<binary content skipped>"},
		{"octet stream", "abcd", "Application/Octet-Stream; charset=UTF-8", 4, "<binary content skipped>"},
		{"image", "abcd", "image/png", 4, "<binary content skipped>"},
		{"video", "abcd", "video/mp4", 4, "<binary content skipped>"},
		{"audio", "abcd", "audio/mpeg", 4, "<binary content skipped>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			header := http.Header{"Content-Type": []string{tc.contentType}}
			// When
			got := previewResponseBody([]byte(tc.body), tc.limit, header)
			// Then
			if got != tc.want {
				t.Fatalf("preview=%q want=%q", got, tc.want)
			}
		})
	}
}

func TestRedactedURL_EncodedAndMalformedKeysPreserveWireQuery(t *testing.T) {
	// Given
	u := &url.URL{Scheme: "https", Host: "api.test", Path: "/orders", RawQuery: "x=a+b&api%5Fkey=first&api%5Fkey=second&=empty&&tok%en=visible&secret%=hidden&token&x=%2f"}
	original := u.String()
	// When
	got := redactedURL(u)
	// Then
	want := "https://api.test/orders?x=a+b&api%5Fkey=[redacted]&api%5Fkey=[redacted]&=empty&&tok%en=visible&secret%=[redacted]&token=[redacted]&x=%2f"
	if got != want {
		t.Fatalf("redacted URL=%q want=%q", got, want)
	}
	if u.String() != original {
		t.Fatalf("wire URL mutated: %q", u.String())
	}
}
