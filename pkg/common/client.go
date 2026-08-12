package common

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/DevNewbie1826/krex/pkg/common/gzipclient"
	"github.com/goccy/go-json"
)

const defaultDebugBodyPreviewSize = 2048

type BaseClient struct {
	BaseUrl      string
	ApiKey       string
	ApiSecretKey string
	Passphrase   string
	HttpClient   *http.Client
	Signer       Signer
	ErrorDecoder ErrorDecoder

	debugWriter          io.Writer
	debugBodyPreviewSize int
	debugMu              sync.Mutex
}

type Signer func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error
type ErrorDecoder func(r io.Reader, statusCode int) (matched bool, err error)

type Option func(*BaseClient)

func WithDebug(w io.Writer) Option {
	return func(c *BaseClient) {
		c.debugWriter = w
	}
}

func NewClient(baseUrl, apiKey, apiSecretKey, passphrase string, signer Signer, decodeError ErrorDecoder, options ...Option) *BaseClient {
	client := &BaseClient{
		BaseUrl:              baseUrl,
		ApiKey:               apiKey,
		ApiSecretKey:         apiSecretKey,
		Passphrase:           passphrase,
		HttpClient:           gzipclient.New(http.DefaultClient),
		Signer:               signer,
		ErrorDecoder:         decodeError,
		debugBodyPreviewSize: defaultDebugBodyPreviewSize,
	}

	for _, option := range options {
		option(client)
	}

	return client
}

func (p *BaseClient) DoQuery(ctx context.Context, method string, auth bool, path string, params map[string]any, result any) error {
	sortKeys := SortKeys(params)
	query := BuildQueryParams(sortKeys, params)

	apiURL := BuildURL(p.BaseUrl, path, query)
	req, err := http.NewRequestWithContext(ctx, method, apiURL, nil)
	if err != nil {
		return fmt.Errorf("요청 생성 실패: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	if auth {
		if p.Signer == nil {
			return fmt.Errorf("Signer가 설정되지 않았습니다")
		}
		if err := p.Signer(p, sortKeys, params, req); err != nil {
			return fmt.Errorf("인증 토큰 생성 실패: %w", err)
		}
	}

	return p.send(req, result)
}

func (p *BaseClient) DoBody(ctx context.Context, method string, auth bool, path string, params map[string]any, result any) error {
	sortKeys := SortKeys(params)
	body, err := BuildBodyParams(sortKeys, params)
	if err != nil {
		return fmt.Errorf("body 직렬화 실패: %w", err)
	}

	apiURL := BuildURL(p.BaseUrl, path, "")
	req, err := http.NewRequestWithContext(ctx, method, apiURL, strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("요청 생성 실패: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	if auth {
		if p.Signer == nil {
			return fmt.Errorf("Signer가 설정되지 않았습니다")
		}
		if err := p.Signer(p, sortKeys, params, req); err != nil {
			return fmt.Errorf("인증 토큰 생성 실패: %w", err)
		}
	}

	return p.send(req, result)
}

func (p *BaseClient) send(req *http.Request, result any) error {
	client := p.HttpClient
	if client == nil {
		client = http.DefaultClient
	}

	if p.debugWriter != nil {
		p.debugMu.Lock()
		writeDebugRequest(p.debugWriter, req)
		p.debugMu.Unlock()
	}

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("API 요청 실패: %w", err)
	}

	// Only drain the response body once it has been fully consumed (reading to
	// EOF recycles the connection for keep-alive). Early-return paths such as
	// result == nil or a matched ErrorDecoder may leave a slow or unbounded
	// stream behind, so those close the body directly instead of waiting for
	// EOF that may never arrive.
	bodyFullyRead := false
	defer func() {
		if bodyFullyRead {
			drainAndClose(res.Body)
			return
		}
		_ = res.Body.Close()
	}()

	var body []byte
	isDebug := p.debugWriter != nil
	if isDebug {
		var err error
		body, err = io.ReadAll(res.Body)
		if err != nil {
			return fmt.Errorf("응답 본문 읽기 실패: %w", err)
		}
		bodyFullyRead = true

		p.debugMu.Lock()
		writeDebugResponse(p.debugWriter, res, body, p.debugBodyPreviewSize)
		p.debugMu.Unlock()
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		if p.ErrorDecoder != nil {
			var bodyReader io.Reader = res.Body
			if isDebug {
				bodyReader = bytes.NewReader(body)
			}
			matched, err := p.ErrorDecoder(bodyReader, res.StatusCode)
			if matched {
				return err
			}
		}
		return fmt.Errorf("API 요청 실패 (상태 코드 %d)", res.StatusCode)
	}

	if res.StatusCode == http.StatusNoContent {
		return nil
	}

	if isDebug {
		if res.StatusCode == http.StatusNoContent || result == nil {
			return nil
		}

		if err := json.NewDecoder(bytes.NewReader(body)).Decode(result); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			if p.ErrorDecoder != nil {
				matched, decodeErr := p.ErrorDecoder(bytes.NewReader(body), res.StatusCode)
				if matched {
					return decodeErr
				}
			}
			return fmt.Errorf("JSON 파싱 실패: %w", err)
		}

		return nil
	}

	if result == nil {
		return nil
	}

	decodedBody, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("응답 본문 읽기 실패: %w", err)
	}
	bodyFullyRead = true

	if err := json.NewDecoder(bytes.NewReader(decodedBody)).Decode(result); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		if p.ErrorDecoder != nil {
			matched, decodeErr := p.ErrorDecoder(bytes.NewReader(decodedBody), res.StatusCode)
			if matched {
				return decodeErr
			}
		}
		return fmt.Errorf("JSON 파싱 실패: %w", err)
	}

	return nil
}

func shouldMaskHeader(key string) bool {
	lower := strings.ToLower(key)
	if lower == "authorization" || lower == "cookie" || lower == "set-cookie" {
		return true
	}

	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "api-key") || strings.Contains(lower, "api_key")
}

func shouldMaskQueryKey(key string) bool {
	lower := strings.ToLower(key)
	return strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key")
}

// redactedURL returns the URL string with values of credential-bearing query
// parameters (e.g. access_token, api_key, client_secret) replaced by
// "[redacted]" so debug output never leaks reusable credentials. Non-sensitive
// parameters and the raw query ordering are preserved as sent.
func redactedURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	if u.RawQuery == "" {
		return u.String()
	}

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
		if shouldMaskQueryKey(key) {
			parts[i] = rawKey + "=[redacted]"
		}
	}

	cp := *u
	cp.RawQuery = strings.Join(parts, "&")
	return cp.String()
}

func writeDebugRequest(w io.Writer, req *http.Request) {
	fmt.Fprintf(w, "[REQUEST] %s %s\n", req.Method, redactedURL(req.URL))
	fmt.Fprintf(w, "[REQUEST] Content-Length: %d\n", req.ContentLength)
	fmt.Fprintln(w, "[REQUEST] Headers:")
	for name, values := range req.Header {
		for _, value := range values {
			if shouldMaskHeader(name) {
				fmt.Fprintf(w, "  %s: [redacted]\n", name)
				continue
			}
			fmt.Fprintf(w, "  %s: %s\n", name, value)
		}
	}
	fmt.Fprintln(w)
}

func writeDebugResponse(w io.Writer, res *http.Response, body []byte, previewSize int) {
	fmt.Fprintf(w, "[RESPONSE] %s\n", res.Status)
	fmt.Fprintln(w, "[RESPONSE] Headers:")
	for name, values := range res.Header {
		for _, value := range values {
			if shouldMaskHeader(name) {
				fmt.Fprintf(w, "  %s: [redacted]\n", name)
				continue
			}
			fmt.Fprintf(w, "  %s: %s\n", name, value)
		}
	}

	fmt.Fprintf(w, "[RESPONSE] Body preview (%d bytes):\n", previewSize)
	fmt.Fprintln(w, previewResponseBody(body, previewSize, res.Header))
	fmt.Fprintln(w)
}

func previewResponseBody(body []byte, previewSize int, header http.Header) string {
	if len(body) == 0 {
		return ""
	}

	if isBinaryContent(body, header) {
		return "<binary content skipped>"
	}

	if previewSize <= 0 || previewSize > len(body) {
		previewSize = len(body)
	}

	preview := string(body[:previewSize])
	if len(body) > previewSize {
		return fmt.Sprintf("%s... (truncated)", preview)
	}

	return preview
}

func isBinaryContent(body []byte, header http.Header) bool {
	contentType := strings.ToLower(header.Get("Content-Type"))
	if strings.Contains(contentType, "application/octet-stream") || strings.HasPrefix(contentType, "image/") || strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/") {
		return true
	}

	return bytes.IndexByte(body, 0) >= 0 || !utf8.Valid(body)
}

func drainAndClose(r io.ReadCloser) {
	_, _ = io.Copy(io.Discard, r)
	_ = r.Close()
}
