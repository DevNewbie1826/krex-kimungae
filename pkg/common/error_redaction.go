package common

import (
	"fmt"
	"net/url"
	"strings"
)

// redactedErrorURL returns rawURL with the values of the signature and
// credential query parameters replaced by "[redacted]". The existing debug
// redactor handles credential keys; this addendum masks signature until the
// shared query predicate includes it. Parameter order and other bytes are
// preserved.
func redactedErrorURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.RawQuery == "" {
		return rawURL
	}

	if strings.Contains(strings.ToLower(u.RawQuery), "signature") {
		parts := strings.Split(u.RawQuery, "&")
		for i, part := range parts {
			rawKey, _, _ := strings.Cut(part, "=")
			if rawKey == "" {
				continue
			}
			key, err := url.QueryUnescape(rawKey)
			if err != nil {
				key = rawKey
			}
			if strings.EqualFold(key, "signature") {
				parts[i] = rawKey + "=[redacted]"
			}
		}
		u.RawQuery = strings.Join(parts, "&")
	}

	return redactedURL(u)
}

// wrapRequestError wraps a transport error from client.Do. A *url.Error URL can
// contain a signed query string, so it is shallow-copied with sensitive query
// values masked while the underlying error chain is preserved.
func wrapRequestError(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return fmt.Errorf("API 요청 실패: %w", redactURLError(ue))
	}
	return fmt.Errorf("API 요청 실패: %w", err)
}

func redactURLError(ue *url.Error) *url.Error {
	cp := *ue
	cp.URL = redactedErrorURL(ue.URL)
	return &cp
}
