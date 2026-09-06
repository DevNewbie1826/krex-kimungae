package common

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/DevNewbie1826/krex/pkg/common/gzipclient"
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
