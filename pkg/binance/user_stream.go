package binance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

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
//
// 서명 구독을 재연결 후에도 유지하려면 UserDataStreamSubscriber 를 쓰세요.
// NewUserDataStreamClient 로 직접 Subscribe 하면 ws 는 원본 바이트를 그대로
// 재전송하므로, 만료된 timestamp 가 담긴 구독이 서버에서 거부됩니다.
func NewUserDataStreamClient(opts ...ws.Option) *ws.BaseWsClient {
	return ws.NewBaseWsClient(WsApiBaseURL, opts...)
}

// UserDataStreamSubscriber 는 계좌 스트림 서명 구독을 관리합니다.
//
// 서명 파라미터에는 timestamp 가 들어가고 서버는 recvWindow 로 이를 검증합니다.
// 재연결 시 ws 는 등록된 페이로드를 재전송하므로, 그대로 두면 만료된 timestamp 와
// 서명이 전송되어 -1021 로 거부되고 클라이언트만 구독 중이라고 믿게 됩니다.
// 이 타입은 재전송 직전에 같은 id 로 다시 서명해 그 문제를 없앱니다.
type UserDataStreamSubscriber struct {
	wsClient *ws.BaseWsClient
	client   *Client

	mu         sync.Mutex
	registered map[string]userDataStreamRegistration
}

type userDataStreamRegistration struct {
	payload []byte // ws 에 등록된 원본 (해제 시 동일 바이트가 필요)
	filter  *UserDataStreamFilter
}

// NewUserDataStreamSubscriber 는 서명 구독을 자동 갱신하는 도우미를 만듭니다.
// client 는 API 키와 서버 시각 오프셋(SyncTime)을 제공하고, wsClient 는 전송을 담당합니다.
// 재연결 재전송 훅을 wsClient 에 설치하므로, 이 클라이언트의 구독은 모두 이 타입으로
// 관리해야 합니다.
func NewUserDataStreamSubscriber(wsClient *ws.BaseWsClient, client *Client) *UserDataStreamSubscriber {
	s := &UserDataStreamSubscriber{
		wsClient:   wsClient,
		client:     client,
		registered: make(map[string]userDataStreamRegistration),
	}
	wsClient.SetReplayTransform(s.ReplayTransform)

	return s
}

// cloneUserDataStreamFilter 는 호출자가 이후에 필터를 바꿔도 저장된 재전송 필터가
// 영향을 받지 않도록 슬라이스를 모두 복사한 스냅샷을 만듭니다.
func cloneUserDataStreamFilter(filter *UserDataStreamFilter) *UserDataStreamFilter {
	if filter == nil {
		return nil
	}

	return &UserDataStreamFilter{
		EventTypes:     append([]string(nil), filter.EventTypes...),
		Symbols:        append([]string(nil), filter.Symbols...),
		Assets:         append([]string(nil), filter.Assets...),
		ExecutionTypes: append([]string(nil), filter.ExecutionTypes...),
	}
}

// Subscribe 는 현재 서버 시각으로 서명한 구독을 전송하고 등록합니다.
// 필터는 호출자의 객체와 분리된 스냅샷으로 보관하므로 구독 후 호출자가 필터를
// 바꿔도 재연결 재전송에는 처음 구독한 필터가 그대로 쓰입니다.
// 재연결되면 같은 id 와 필터로 다시 서명해 재전송합니다.
func (s *UserDataStreamSubscriber) Subscribe(requestID string, filter *UserDataStreamFilter) ([]byte, error) {
	if requestID == "" {
		return nil, errMissing("requestID")
	}

	snapshot := cloneUserDataStreamFilter(filter)
	payload, err := s.sign(requestID, snapshot)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	previous, hadPrevious := s.registered[requestID]

	if err := s.wsClient.Subscribe(payload); err != nil {
		// 재구독 전송이 실패하면 이전 성공 등록과 그 ws 페이로드를 그대로 둡니다.
		// 여기서 지우면 이미 살아 있던 스트림이 재연결 replay 에서 사라집니다.
		return nil, err
	}

	if hadPrevious && !bytes.Equal(previous.payload, payload) {
		// 새 페이로드가 ws 에 등록된 뒤에야 이전 페이로드를 해제합니다.
		// 먼저 해제하면 전송 실패 시 이전 ws 등록을 되돌릴 방법이 없습니다.
		s.wsClient.Unsubscribe(previous.payload)
	}

	s.registered[requestID] = userDataStreamRegistration{
		payload: append([]byte(nil), payload...),
		filter:  snapshot,
	}

	return payload, nil
}

// Unsubscribe 는 해당 id 의 구독을 등록에서 제거하고 서버 구독 해제 요청을 보냅니다.
// subscriptionID 가 nil 이면 해당 세션의 모든 구독을 해제하므로 로컬 등록과 ws 에
// 등록된 페이로드도 모두 정리합니다.
func (s *UserDataStreamSubscriber) Unsubscribe(requestID string, subscriptionID *int) error {
	s.mu.Lock()
	var removed []userDataStreamRegistration
	if subscriptionID == nil {
		for _, registration := range s.registered {
			removed = append(removed, registration)
		}
		clear(s.registered)
	} else if registration, ok := s.registered[requestID]; ok {
		delete(s.registered, requestID)
		removed = append(removed, registration)
	}
	for _, registration := range removed {
		s.wsClient.Unsubscribe(registration.payload)
	}
	s.mu.Unlock()

	payload, err := UserDataStreamUnsubscribePayload(requestID, subscriptionID)
	if err != nil {
		return err
	}

	return s.wsClient.Send(payload)
}

// ReplayTransform 은 ws.WithReplayTransform 에 넘길 훅입니다.
// 저장된 페이로드의 id 로 필터를 찾아 새 timestamp 로 다시 서명합니다.
// 등록되지 않은 페이로드(예: 시세 구독)는 그대로 돌려줍니다.
func (s *UserDataStreamSubscriber) ReplayTransform(payload []byte) ([]byte, error) {
	requestID, ok := subscribeRequestID(payload)
	if !ok {
		return payload, nil
	}

	s.mu.Lock()
	registration, found := s.registered[requestID]
	s.mu.Unlock()

	if !found {
		// 이 타입으로 등록하지 않은 구독입니다. 재서명할 자격 증명이 없으므로
		// 만료된 바이트를 보내느니 재전송을 건너뜁니다.
		return nil, fmt.Errorf("계좌 스트림 구독 %q 는 UserDataStreamSubscriber 로 등록되지 않아 재연결 시 다시 서명할 수 없습니다", requestID)
	}

	return s.sign(requestID, registration.filter)
}

// sign 은 현재 (보정된) 서버 시각으로 서명한 구독 페이로드를 만듭니다.
func (s *UserDataStreamSubscriber) sign(requestID string, filter *UserDataStreamFilter) ([]byte, error) {
	return UserDataStreamSubscribePayload(
		requestID,
		s.client.ApiKey,
		s.client.ApiSecretKey,
		s.client.sg.timestamp(),
		filter,
	)
}

// subscribeRequestID 는 서명 구독 페이로드에서 id 를 꺼냅니다.
// userDataStream.subscribe.signature 요청이 아니면 false 입니다.
func subscribeRequestID(payload []byte) (string, bool) {
	var req userDataStreamWire
	if err := json.Unmarshal(payload, &req); err != nil {
		return "", false
	}
	if req.Method != "userDataStream.subscribe.signature" || req.ID == "" {
		return "", false
	}

	return req.ID, true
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
