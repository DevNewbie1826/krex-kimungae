package binance

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/goccy/go-json"
)

const (
	// DefaultBaseURL 은 Binance Spot REST API 운영 엔드포인트입니다.
	DefaultBaseURL = "https://api.binance.com"
	// TestnetBaseURL 은 Binance Spot Testnet 엔드포인트입니다(테스트넷 키 필요).
	TestnetBaseURL = "https://testnet.binance.vision"

	defaultRecvWindow = 5000  // Binance 권장 기본값(ms)
	maxRecvWindow     = 60000 // Binance 허용 상한(ms)
)

// Client 는 Binance Spot REST 클라이언트입니다.
// pkg/upbit 과 동일하게 common.BaseClient 를 임베드하고, 인증만 HMAC-SHA256 서명으로 교체합니다.
type Client struct {
	*common.BaseClient
	sg *signer
}

// Option 은 Binance 전용 클라이언트 옵션입니다.
type Option func(*Client)

// WithBaseURL 은 REST 엔드포인트를 교체합니다(테스트넷 전환 등).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.BaseClient.BaseUrl = strings.TrimRight(baseURL, "/")
	}
}

// WithRecvWindow 는 서명 요청의 recvWindow(ms)를 설정합니다. 60,000ms 를 넘으면 상한으로 보정합니다.
func WithRecvWindow(ms int64) Option {
	return func(c *Client) {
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

// WithDebug 는 요청/응답 디버그 출력을 활성화합니다.
func WithDebug(w io.Writer) Option {
	return func(c *Client) {
		common.WithDebug(w)(c.BaseClient)
	}
}

// withClock 은 서명 타임스탬프의 기준 시계를 교체합니다. 테스트 전용입니다.
func withClock(now func() time.Time) Option {
	return func(c *Client) {
		c.sg.now = now
	}
}

// NewClient 는 Binance Spot 클라이언트를 생성합니다.
// 공개(비서명) 엔드포인트만 쓸 때는 키를 비워두면 됩니다.
func NewClient(apiKey, apiSecretKey string, opts ...Option) *Client {
	sg := &signer{
		recvWindow: defaultRecvWindow,
		now:        time.Now,
	}

	client := &Client{
		BaseClient: common.NewClient(DefaultBaseURL, apiKey, apiSecretKey, "", sg.sign, decodeError),
		sg:         sg,
	}

	for _, opt := range opts {
		opt(client)
	}

	return client
}

// signer 는 Binance 서명 요청을 처리합니다.
// 서명 대상은 "실제로 전송되는 쿼리 문자열"이므로, 정렬/인코딩 결과가 곧 서명 입력이 됩니다.
type signer struct {
	recvWindow int64
	offsetMs   atomic.Int64 // 서버시각 - 로컬시각 (ms)
	now        func() time.Time
}

func (s *signer) timestamp() int64 {
	return s.now().UnixMilli() + s.offsetMs.Load()
}

func (s *signer) sign(bc *common.BaseClient, keys []string, params map[string]any, req *http.Request) error {
	if bc.ApiKey != "" {
		req.Header.Set("X-MBX-APIKEY", bc.ApiKey)
	}

	payload := req.URL.RawQuery
	if payload != "" {
		payload += "&"
	}
	payload += "timestamp=" + strconv.FormatInt(s.timestamp(), 10)
	if s.recvWindow > 0 {
		payload += "&recvWindow=" + strconv.FormatInt(s.recvWindow, 10)
	}

	req.URL.RawQuery = payload + "&signature=" + hmacSHA256Hex(bc.ApiSecretKey, payload)
	return nil
}

func hmacSHA256Hex(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// ServerTime 은 GET /api/v3/time 응답입니다.
type ServerTime struct {
	ServerTime int64 `json:"serverTime"` // 서버 시각 (ms)
}

// SyncTime 은 서버 시각을 조회해 서명 타임스탬프 오프셋을 보정하고, 조회한 서버 시각(ms)을 반환합니다.
// 로컬 시계가 틀어져 -1021(Timestamp outside of recvWindow) 이 발생할 때 호출하세요.
// 반환값은 오프셋이 아니라 서버 시각 자체이므로 그대로 timestamp 파라미터로 쓸 수 있습니다.
func (c *Client) SyncTime(ctx context.Context) (int64, error) {
	var res ServerTime
	if err := c.DoQuery(ctx, http.MethodGet, false, "/api/v3/time", nil, &res); err != nil {
		return 0, err
	}

	c.sg.offsetMs.Store(res.ServerTime - c.sg.now().UnixMilli())
	return res.ServerTime, nil
}

// ErrorResponse 는 Binance 표준 에러 응답입니다: {"code":-1121,"msg":"Invalid symbol."}
type ErrorResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (e ErrorResponse) Error() string {
	return fmt.Sprintf("API 에러: %s (코드: %d)", e.Msg, e.Code)
}

// IsCode 는 err 가 Binance 에러이고 코드가 일치하는지 확인합니다.
func IsCode(err error, code int) bool {
	var apiErr ErrorResponse
	return errors.As(err, &apiErr) && apiErr.Code == code
}

// CancelReplaceError 는 cancelReplace 부분 실패(HTTP 400/409) 응답입니다.
// cancelResult/newOrderResult 로 어느 단계가 실패했는지 알 수 있습니다.
type CancelReplaceError struct {
	Code             int               `json:"code"`
	Msg              string            `json:"msg"`
	CancelResult     string            `json:"cancelResult"`
	NewOrderResult   string            `json:"newOrderResult"`
	CancelResponse   *Order            `json:"cancelResponse"`
	NewOrderResponse *NewOrderResponse `json:"newOrderResponse"`
	// CancelError 는 취소 단계가 {"code":...,"msg":...} 오류로 실패했을 때의 응답입니다.
	// 성공했거나 응답이 없으면 nil 입니다.
	CancelError *ErrorResponse `json:"cancelError,omitempty"`
	// NewOrderError 는 새 주문 단계가 {"code":...,"msg":...} 오류로 실패했을 때의 응답입니다.
	// 성공했거나 응답이 없으면 nil 입니다.
	NewOrderError *ErrorResponse `json:"newOrderError,omitempty"`
}

func (e CancelReplaceError) Error() string {
	return fmt.Sprintf("cancelReplace 실패: cancel=%s newOrder=%s (%s, 코드: %d)",
		e.CancelResult, e.NewOrderResult, e.Msg, e.Code)
}

// Unwrap 은 같은 Code/Msg 를 가진 ErrorResponse 를 반환합니다.
// 기존 호출자가 errors.As(err, &ErrorResponse) 나 IsCode 로 검사해도 잡히게 합니다.
func (e CancelReplaceError) Unwrap() error {
	return ErrorResponse{Code: e.Code, Msg: e.Msg}
}

// cancelReplaceResults 는 cancelReplace 부분 실패 응답의 단계별 결과입니다.
// Binance 는 이 필드들을 `data` 아래에 중첩해 보내지만, 최상위에 두는 형식도 있습니다.
// 단계별 응답은 주문 객체일 수도 있고 {"code":...,"msg":...} 오류 객체일 수도 있어
// 원문을 보존한 뒤 decodeCancelReplaceStage 로 구분합니다.
type cancelReplaceResults struct {
	CancelResult     string          `json:"cancelResult"`
	NewOrderResult   string          `json:"newOrderResult"`
	CancelResponse   json.RawMessage `json:"cancelResponse"`
	NewOrderResponse json.RawMessage `json:"newOrderResponse"`
}

// decodeCancelReplaceStage 는 단계별 응답을 해석합니다.
// {"code":...,"msg":...} 오류 객체면 주문 응답은 nil 로 두고 ErrorResponse 로 돌려줍니다.
func decodeCancelReplaceStage[T any](raw json.RawMessage) (*T, *ErrorResponse) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}

	var errResp ErrorResponse
	if json.Unmarshal(trimmed, &errResp) == nil && (errResp.Code != 0 || strings.TrimSpace(errResp.Msg) != "") {
		return nil, &errResp
	}

	var response T
	if json.Unmarshal(trimmed, &response) != nil {
		return nil, nil
	}
	return &response, nil
}

func decodeError(r io.Reader, statusCode int) (bool, error) {
	body, err := io.ReadAll(r)
	if err != nil {
		return false, fmt.Errorf("응답 본문 읽기 실패: %w", err)
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return false, nil
	}

	// Binance 는 cancelReplace 부분 실패 결과를 `data` 아래에 중첩해 보내지만,
	// 최상위에 두는 형식도 있어 둘 다 읽어 공개 CancelReplaceError 로 옮깁니다.
	var envelope struct {
		Code int                   `json:"code"`
		Msg  string                `json:"msg"`
		Data *cancelReplaceResults `json:"data"`
	}
	if json.Unmarshal(body, &envelope) == nil {
		results := cancelReplaceResults{}
		if envelope.Data != nil {
			results = *envelope.Data
		} else if json.Unmarshal(body, &results) != nil {
			results = cancelReplaceResults{}
		}
		if results.CancelResult != "" || results.NewOrderResult != "" {
			cancelResponse, cancelErr := decodeCancelReplaceStage[Order](results.CancelResponse)
			newOrderResponse, newOrderErr := decodeCancelReplaceStage[NewOrderResponse](results.NewOrderResponse)
			return true, CancelReplaceError{
				Code:             envelope.Code,
				Msg:              envelope.Msg,
				CancelResult:     results.CancelResult,
				NewOrderResult:   results.NewOrderResult,
				CancelResponse:   cancelResponse,
				NewOrderResponse: newOrderResponse,
				CancelError:      cancelErr,
				NewOrderError:    newOrderErr,
			}
		}
	}

	var errResp ErrorResponse
	if json.Unmarshal(body, &errResp) == nil && (errResp.Code != 0 || strings.TrimSpace(errResp.Msg) != "") {
		return true, errResp
	}

	return false, nil
}
