package common

import (
	"fmt"
	"net/url"
	"strings"
)

func shouldMaskErrorQueryKey(key string) bool {
	if strings.EqualFold(key, "signature") {
		return true
	}

	lower := strings.ToLower(key)
	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key")
}

// redactedErrorURL returns rawURL with the values of signature and credential
// query parameters replaced by "[redacted]". Parameter order and all other
// bytes are preserved.
func redactedErrorURL(rawURL string) string {
	base, fragment, hasFragment := strings.Cut(rawURL, "#")
	prefix, query, hasQuery := strings.Cut(base, "?")
	if !hasQuery || query == "" {
		return rawURL
	}

	parts := strings.Split(query, "&")
	for i, part := range parts {
		rawKey, _, _ := strings.Cut(part, "=")
		if rawKey == "" {
			continue
		}
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			key = rawKey
		}
		if shouldMaskErrorQueryKey(key) {
			parts[i] = rawKey + "=[redacted]"
		}
	}

	redacted := prefix + "?" + strings.Join(parts, "&")
	if hasFragment {
		redacted += "#" + fragment
	}
	return redacted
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
