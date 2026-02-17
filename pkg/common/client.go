package common

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/devNewbie1826/krex/pkg/common/gzipclient"
	"github.com/goccy/go-json"
)

type BaseClient struct {
	BaseUrl      string
	ApiKey       string
	ApiSecretKey string
	Passphrase   string
	HttpClient   *http.Client
	Signer       Signer
	ErrorDecoder ErrorDecoder
}

type Signer func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error
type ErrorDecoder func(r io.Reader, statusCode int) (matched bool, err error)

func NewClient(baseUrl, apiKey, apiSecretKey, passphrase string, signer Signer, decodeError ErrorDecoder) *BaseClient {
	return &BaseClient{
		BaseUrl:      baseUrl,
		ApiKey:       apiKey,
		ApiSecretKey: apiSecretKey,
		Passphrase:   passphrase,
		HttpClient:   gzipclient.New(http.DefaultClient),
		Signer:       signer,
		ErrorDecoder: decodeError,
	}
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

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("API 요청 실패: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		if p.ErrorDecoder != nil {
			matched, err := p.ErrorDecoder(res.Body, res.StatusCode)
			if matched {
				return err
			}
		}
		return fmt.Errorf("API 요청 실패 (상태 코드 %d)", res.StatusCode)
	}

	if res.StatusCode == http.StatusNoContent {
		return nil
	}

	if result == nil {
		return nil
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("응답 본문 읽기 실패: %w", err)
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
