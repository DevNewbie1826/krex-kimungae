package binance

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DevNewbie1826/krex/pkg/common"
)

const (
	// DefaultFuturesBaseURL 은 Binance USDⓈ-M 선물(fapi) 운영 엔드포인트입니다.
	DefaultFuturesBaseURL = "https://fapi.binance.com"
	// FuturesTestnetBaseURL 은 Binance USDⓈ-M 선물 테스트넷 엔드포인트입니다(테스트넷 키 필요).
	FuturesTestnetBaseURL = "https://testnet.binancefuture.com"
)

// FuturesClient 는 Binance USDⓈ-M 선물(fapi) REST 클라이언트입니다.
// 스팟 Client 와 타입을 분리해, 스팟 경로 메서드를 선물 엔드포인트에서 호출하는 실수를 막습니다.
// 서명기(signer)는 스팟과 같은 구현을 공유합니다.
type FuturesClient struct {
	*common.BaseClient
	sg *signer
}

// FuturesOption 은 선물 클라이언트 옵션입니다.
type FuturesOption func(*FuturesClient)

// WithFuturesBaseURL 은 선물 REST 엔드포인트를 교체합니다(테스트넷 전환 등).
func WithFuturesBaseURL(baseURL string) FuturesOption {
	return func(c *FuturesClient) {
		c.BaseClient.BaseUrl = strings.TrimRight(baseURL, "/")
	}
}

// WithFuturesRecvWindow 는 선물 서명 요청의 recvWindow(ms)를 설정합니다. 60,000ms 를 넘으면 상한으로 보정합니다.
func WithFuturesRecvWindow(ms int64) FuturesOption {
	return func(c *FuturesClient) {
		if ms <= 0 {
			c.sg.recvWindow = defaultRecvWindow
			return
		}
		if ms > maxRecvWindow {
			ms = maxRecvWindow
		}
		c.sg.recvWindow = ms
	}
}

// WithFuturesDebug 는 요청/응답 디버그 출력을 활성화합니다.
func WithFuturesDebug(w io.Writer) FuturesOption {
	return func(c *FuturesClient) {
		common.WithDebug(w)(c.BaseClient)
	}
}

// NewFuturesClient 는 Binance USDⓈ-M 선물 클라이언트를 생성합니다.
// 공개(비서명) 엔드포인트만 쓸 때는 키를 비워두면 됩니다.
func NewFuturesClient(apiKey, apiSecretKey string, opts ...FuturesOption) *FuturesClient {
	sg := &signer{
		recvWindow: defaultRecvWindow,
		now:        time.Now,
	}

	client := &FuturesClient{
		BaseClient: common.NewClient(DefaultFuturesBaseURL, apiKey, apiSecretKey, "", sg.sign, decodeError),
		sg:         sg,
	}

	for _, opt := range opts {
		opt(client)
	}

	return client
}

// SyncTime 은 선물 서버 시각(GET /fapi/v1/time)을 조회해 서명 타임스탬프 오프셋을 보정하고,
// 조회한 서버 시각(ms)을 반환합니다. 로컬 시계가 틀어져 -1021 이 발생할 때 호출하세요.
func (c *FuturesClient) SyncTime(ctx context.Context) (int64, error) {
	var res ServerTime
	if err := c.DoQuery(ctx, http.MethodGet, false, "/fapi/v1/time", nil, &res); err != nil {
		return 0, err
	}

	c.sg.offsetMs.Store(res.ServerTime - c.sg.now().UnixMilli())
	return res.ServerTime, nil
}
