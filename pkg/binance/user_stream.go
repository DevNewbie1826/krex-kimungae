package binance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

// Binance 는 2026년부로 Spot REST listenKey 엔드포인트(POST/PUT/DELETE /api/v3/userDataStream)를
// 폐지하고, WebSocket API 의 userDataStream.subscribe.signature 로 계좌 스트림을 구독합니다.
// (docs: web-socket-api.md#user-data-stream-subscribe-signature)
// 이 파일은 그 요청을 만드는 헬퍼입니다.

// userDataStreamWire 는 WebSocket API 로 보낼 계좌 스트림 제어 요청입니다.
type userDataStreamWire struct {
	ID     string         `json:"id"`               // 요청 식별자
	Method string         `json:"method"`           // userDataStream.subscribe.signature / .unsubscribe
	Params map[string]any `json:"params,omitempty"` // 서명된 파라미터
}

func (r userDataStreamWire) marshal() ([]byte, error) {
	// encoding/json 기본값은 &, <, > 를 \u0026 처럼 이스케이프합니다.
	// 그러면 서명 대상(JSON() 원문)과 전송 바이트가 달라져 서명 검증이 실패하므로 끕니다.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return nil, fmt.Errorf("계좌 스트림 요청 직렬화 실패: %w", err)
	}

	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// UserDataStreamFilter 는 구독 필터입니다. (키는 이벤트 페이로드의 짧은 필드명)
// e: 이벤트 타입, s: 심볼, a: 자산, x: 체결 유형. 미지정 시 전체 이벤트를 받습니다.
type UserDataStreamFilter struct {
	EventTypes     []string `json:"e,omitempty"` // executionReport, balanceUpdate 등
	Symbols        []string `json:"s,omitempty"` // 예: BTCUSDT
	Assets         []string `json:"a,omitempty"` // 예: BTC
	ExecutionTypes []string `json:"x,omitempty"` // NEW, TRADE, CANCELED 등
}

// isEmpty 는 필터가 비어 있는지 확인합니다. 빈 필터 객체는 서버가 거부합니다.
func (f UserDataStreamFilter) isEmpty() bool {
	return len(f.EventTypes) == 0 && len(f.Symbols) == 0 && len(f.Assets) == 0 && len(f.ExecutionTypes) == 0
}

// JSON 은 필터를 키 정렬·공백 없는 JSON 으로 직렬화합니다.
// 서명 대상 문자열과 실제 전송 파라미터가 동일해야 하므로 이 형식을 그대로 씁니다.
func (f UserDataStreamFilter) JSON() string {
	var b strings.Builder

	b.WriteByte('{')
	first := true

	writeKey := func(key string, values []string) {
		if len(values) == 0 {
			return
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		b.WriteString(quoteJSONString(key))
		b.WriteByte(':')
		b.WriteByte('[')
		for i, v := range values {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(quoteJSONString(v))
		}
		b.WriteByte(']')
	}

	// 서버는 서명 대상 필터를 알파벳순(a, e, s, x)으로 재구성하므로 이 순서를 지켜야 합니다.
	// (docs: web-socket-api.md "Filter keys must be sorted alphabetically: a, e, s, x")
	writeKey("a", f.Assets)
	writeKey("e", f.EventTypes)
	writeKey("s", f.Symbols)
	writeKey("x", f.ExecutionTypes)

	b.WriteByte('}')
	return b.String()
}

// SignUserDataStream 은 userDataStream.subscribe.signature 요청의 서명을 계산합니다.
//
// 서명 규칙(docs):
//   - params 에서 signature 를 제외한 모든 값을 "key=value" 로 만들고 알파벳순 정렬
//   - 값은 UTF-8 그대로(퍼센트 인코딩 없음)
//   - filter 를 포함하면 filter 도 서명 문자열에 포함(키 정렬, 요소 사이 공백 없음)
//   - HMAC-SHA256 후 hex
//
// timestamp 는 ms 단위입니다.
func SignUserDataStream(apiKey, secretKey string, timestamp int64, filter *UserDataStreamFilter) (params map[string]any, signature string, err error) {
	if apiKey == "" {
		return nil, "", errMissing("apiKey")
	}
	if secretKey == "" {
		return nil, "", errMissing("secretKey")
	}
	if timestamp <= 0 {
		return nil, "", errMissing("timestamp")
	}

	pairs := map[string]string{
		"apiKey":    apiKey,
		"timestamp": strconv.FormatInt(timestamp, 10),
	}

	if filter != nil {
		if filter.isEmpty() {
			return nil, "", fmt.Errorf("filter 는 최소 1개 키가 필요합니다 (빈 필터는 서버가 거부)")
		}
		pairs["filter"] = filter.JSON()
	}

	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var payload strings.Builder
	for i, k := range keys {
		if i > 0 {
			payload.WriteByte('&')
		}
		payload.WriteString(k)
		payload.WriteByte('=')
		payload.WriteString(pairs[k])
	}

	signature = hmacSHA256Hex(secretKey, payload.String())

	params = map[string]any{
		"apiKey":    apiKey,
		"timestamp": timestamp,
		"signature": signature,
	}
	if filter != nil {
		// 서명 대상과 전송 바이트가 반드시 동일해야 하므로 구조체(필드 순서 e,s,a,x)가 아니라
		// JSON() 이 만든 정규화 문자열을 그대로 싣습니다.
		params["filter"] = json.RawMessage(filter.JSON())
	}

	return params, signature, nil
}

// UserDataStreamSubscribePayload 는 서명된 구독 요청 JSON 을 만듭니다.
func UserDataStreamSubscribePayload(requestID, apiKey, secretKey string, timestamp int64, filter *UserDataStreamFilter) ([]byte, error) {
	params, _, err := SignUserDataStream(apiKey, secretKey, timestamp, filter)
	if err != nil {
		return nil, err
	}

	req := userDataStreamWire{
		ID:     requestID,
		Method: "userDataStream.subscribe.signature",
		Params: params,
	}

	return req.marshal()
}

// UserDataStreamUnsubscribePayload 는 구독 해제 요청 JSON 을 만듭니다.
// subscriptionID 가 nil 이면 해당 세션의 모든 구독을 해제합니다.
func UserDataStreamUnsubscribePayload(requestID string, subscriptionID *int) ([]byte, error) {
	req := userDataStreamWire{
		ID:     requestID,
		Method: "userDataStream.unsubscribe",
	}
	if subscriptionID != nil {
		req.Params = map[string]any{"subscriptionId": *subscriptionID}
	}

	return req.marshal()
}

// UserDataStreamResponse 는 WebSocket API 제어 요청의 응답입니다.
type UserDataStreamResponse struct {
	ID     string `json:"id"`     // 요청 식별자 (요청과 동일)
	Status int    `json:"status"` // 200 이면 성공
	Result struct {
		SubscriptionID int `json:"subscriptionId"` // 구독 식별자 (해제 시 사용)
	} `json:"result"`
	Error *struct {
		Code int    `json:"code"` // 에러 코드 (예: -1102, -2014)
		Msg  string `json:"msg"`  // 에러 메시지
	} `json:"error"`
}

// OK 는 응답이 성공인지 확인합니다.
func (r *UserDataStreamResponse) OK() bool {
	return r != nil && r.Error == nil && r.Status == 200
}

// ParseUserDataStreamResponse 는 WebSocket API 응답 프레임을 파싱합니다.
// 서버는 실패도 status=4xx + error 필드로 응답하므로, 에러 필드가 있으면 에러를 반환합니다.
func ParseUserDataStreamResponse(data []byte) (*UserDataStreamResponse, error) {
	var res UserDataStreamResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("계좌 스트림 응답 파싱 실패: %w", err)
	}

	if res.Error != nil {
		return nil, fmt.Errorf("계좌 스트림 요청 실패 (code=%d): %s", res.Error.Code, res.Error.Msg)
	}

	return &res, nil
}

// NewUserDataStreamClient 는 WebSocket API 클라이언트를 만듭니다.
// 서버 ping 은 gws 가 자동 응답하므로 별도 ping 함수가 필요 없습니다.
func NewUserDataStreamClient(opts ...ws.Option) *ws.BaseWsClient {
	return ws.NewBaseWsClient(WsApiBaseURL, opts...)
}

// quoteJSONString 은 문자열 하나를 JSON 리터럴로 만듭니다.
// strconv.Quote 는 \x7f 같은, JSON 에 존재하지 않는 이스케이프를 내보내므로 쓸 수 없고,
// encoding/json 기본 동작은 &, <, > 를 이스케이프해 서명 대상과 전송 바이트를 갈라놓습니다.
// 그래서 HTML 이스케이프를 끈 인코더로 인코딩하고 끝의 개행만 제거합니다.
func quoteJSONString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		// 문자열 인코딩은 실패할 수 없습니다. 방어적으로 빈 리터럴을 돌려줍니다.
		return `""`
	}
	return strings.TrimRight(buf.String(), "\n")
}
