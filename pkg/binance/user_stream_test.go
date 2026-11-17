package binance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DevNewbie1826/krex/pkg/ws"
	"github.com/lxzan/gws"
)

// TestUserDataStreamFilter_JSONSortedNoWhitespace 은 서명 대상이 되는 필터 직렬화가
// 문서 규칙(키 알파벳순 a,e,s,x / 요소 사이 공백 없음)을 지키는지 확인합니다.
// 이 형식이 틀리면 서버 서명 검증이 실패합니다.
func TestUserDataStreamFilter_JSONSortedNoWhitespace(t *testing.T) {
	filter := UserDataStreamFilter{
		Symbols:        []string{"BTCUSDT"},
		EventTypes:     []string{"executionReport"},
		ExecutionTypes: []string{"TRADE"},
		Assets:         []string{"BTC"},
	}

	const want = `{"a":["BTC"],"e":["executionReport"],"s":["BTCUSDT"],"x":["TRADE"]}`
	if got := filter.JSON(); got != want {
		t.Fatalf("filter JSON = %s\nwant %s", got, want)
	}
}

func TestUserDataStreamFilter_OmitsEmptyKeys(t *testing.T) {
	filter := UserDataStreamFilter{EventTypes: []string{"executionReport"}}

	const want = `{"e":["executionReport"]}`
	if got := filter.JSON(); got != want {
		t.Fatalf("filter JSON = %s, want %s", got, want)
	}
}

// TestSignUserDataStream_SortsAndIncludesFilter 는 서명 입력이
// "apiKey=...&filter=...&timestamp=..." 알파벳순인지 확인합니다.
func TestSignUserDataStream_SortsAndIncludesFilter(t *testing.T) {
	filter := &UserDataStreamFilter{EventTypes: []string{"executionReport"}}

	params, signature, err := SignUserDataStream("key", "secret", 1499827319559, filter)
	if err != nil {
		t.Fatalf("SignUserDataStream: %v", err)
	}

	const signed = `apiKey=key&filter={"e":["executionReport"]}&timestamp=1499827319559`
	if want := hmacSHA256Hex("secret", signed); signature != want {
		t.Fatalf("signature = %s, want %s (signed=%q)", signature, want, signed)
	}

	if params["apiKey"] != "key" || params["timestamp"] != int64(1499827319559) {
		t.Fatalf("params = %v", params)
	}
	if params["signature"] != signature {
		t.Fatalf("params signature = %v, want %s", params["signature"], signature)
	}
	if got, ok := params["filter"].(json.RawMessage); !ok || string(got) != filter.JSON() {
		t.Fatalf("params filter = %v, want raw %s", params["filter"], filter.JSON())
	}
}

// TestSignUserDataStream_NoFilter 는 필터 없이 서명할 때 filter 키가
// 서명 입력에 끼어들지 않는지 확인합니다.
func TestSignUserDataStream_NoFilter(t *testing.T) {
	_, signature, err := SignUserDataStream("key", "secret", 1000, nil)
	if err != nil {
		t.Fatalf("SignUserDataStream: %v", err)
	}

	const signed = "apiKey=key&timestamp=1000"
	if want := hmacSHA256Hex("secret", signed); signature != want {
		t.Fatalf("signature = %s, want %s", signature, want)
	}
}

func TestSignUserDataStream_RejectsEmptyFilter(t *testing.T) {
	if _, _, err := SignUserDataStream("key", "secret", 1000, &UserDataStreamFilter{}); err == nil {
		t.Fatal("빈 필터는 에러여야 합니다 (서버가 거부)")
	}
}

func TestSignUserDataStream_RejectsMissingInputs(t *testing.T) {
	tests := []struct {
		name      string
		apiKey    string
		secretKey string
		timestamp int64
	}{
		{"no apiKey", "", "s", 1},
		{"no secretKey", "k", "", 1},
		{"no timestamp", "k", "s", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := SignUserDataStream(tt.apiKey, tt.secretKey, tt.timestamp, nil); err == nil {
				t.Fatal("에러가 반환되어야 합니다")
			}
		})
	}
}

// TestUserDataStreamSubscribePayload_Shape 는 실제 전송 JSON 이
// WebSocket API 요청 형식(method/id/params)과 일치하는지 확인합니다.
func TestUserDataStreamSubscribePayload_Shape(t *testing.T) {
	payload, err := UserDataStreamSubscribePayload("req-1", "key", "secret", 1000,
		&UserDataStreamFilter{EventTypes: []string{"outboundAccountPosition"}})
	if err != nil {
		t.Fatalf("payload: %v", err)
	}

	if !strings.Contains(string(payload), `"method":"userDataStream.subscribe.signature"`) {
		t.Fatalf("method 가 없습니다: %s", payload)
	}
	if !strings.Contains(string(payload), `"id":"req-1"`) {
		t.Fatalf("id 가 없습니다: %s", payload)
	}

	var decoded struct {
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("유효한 JSON 이 아닙니다: %v", err)
	}

	// 서명이 실제 전송 params 로 재계산되는지 확인 (서버와 같은 방식)
	signature, ok := decoded.Params["signature"].(string)
	if !ok || signature == "" {
		t.Fatalf("signature 가 없습니다: %v", decoded.Params)
	}
	if want := hmacSHA256Hex("secret",
		`apiKey=key&filter={"e":["outboundAccountPosition"]}&timestamp=1000`); signature != want {
		t.Fatalf("signature = %s, want %s", signature, want)
	}
}

func TestUserDataStreamUnsubscribePayload(t *testing.T) {
	t.Run("all subscriptions", func(t *testing.T) {
		payload, err := UserDataStreamUnsubscribePayload("req-2", nil)
		if err != nil {
			t.Fatalf("payload: %v", err)
		}
		if !strings.Contains(string(payload), `"method":"userDataStream.unsubscribe"`) {
			t.Fatalf("method 가 없습니다: %s", payload)
		}
		if strings.Contains(string(payload), "params") {
			t.Fatalf("subscriptionId 가 없으면 params 를 생략해야 합니다: %s", payload)
		}
	})

	t.Run("specific subscription", func(t *testing.T) {
		id := 3
		payload, err := UserDataStreamUnsubscribePayload("req-3", &id)
		if err != nil {
			t.Fatalf("payload: %v", err)
		}
		if !strings.Contains(string(payload), `"subscriptionId":3`) {
			t.Fatalf("subscriptionId 가 없습니다: %s", payload)
		}
	})
}

// TestUserDataStreamSubscribePayload_FilterOnWireMatchesSigned 는 4개 키를 모두 가진 필터에서
// 전송되는 filter 바이트가 서명 대상 문자열과 완전히 같은지 확인합니다.
// 둘이 어긋나면(예: 구조체 필드 순서 사용) 서버 서명 검증이 조용히 실패합니다.
func TestUserDataStreamSubscribePayload_FilterOnWireMatchesSigned(t *testing.T) {
	filter := &UserDataStreamFilter{
		Assets:         []string{"BTC"},
		EventTypes:     []string{"executionReport"},
		Symbols:        []string{"BTCUSDT"},
		ExecutionTypes: []string{"TRADE"},
	}

	payload, err := UserDataStreamSubscribePayload("req-1", "key", "secret", 1000, filter)
	if err != nil {
		t.Fatalf("payload: %v", err)
	}

	want := filter.JSON()
	if !strings.Contains(string(payload), `"filter":`+want) {
		t.Fatalf("전송 filter 가 서명 대상과 다릅니다\n signed=%s\n payload=%s", want, payload)
	}

	// 문서 규칙: 키는 알파벳순 a,e,s,x
	if !strings.HasPrefix(want, `{"a":`) {
		t.Fatalf("filter 키 순서가 a,e,s,x 가 아닙니다: %s", want)
	}
}

// TestUserDataStreamSubscribePayload_NoHTMLEscaping 는 필터 값에 &, <, > 가 있어도
// 전송 바이트가 서명 대상과 같은지 확인합니다.
// encoding/json 기본값은 이를 \u0026 처럼 이스케이프해 서명 검증이 깨집니다.
func TestUserDataStreamSubscribePayload_NoHTMLEscaping(t *testing.T) {
	for _, value := range []string{"A&B", "a<b>c"} {
		filter := &UserDataStreamFilter{Assets: []string{value}}

		payload, err := UserDataStreamSubscribePayload("req-1", "key", "secret", 1000, filter)
		if err != nil {
			t.Fatalf("payload(%q): %v", value, err)
		}

		want := filter.JSON()
		if !strings.Contains(string(payload), `"filter":`+want) {
			t.Fatalf("전송 filter 가 서명 대상과 다릅니다 (value=%q)\n signed=%s\n payload=%s",
				value, want, payload)
		}
		if strings.Contains(string(payload), `\u00`) {
			t.Fatalf("전송 바이트에 HTML 이스케이프가 남았습니다: %s", payload)
		}
	}
}

// TestUserDataStreamFilter_JSONIsValidJSON 는 JSON() 출력이 표준 JSON 으로 파싱되는지 확인합니다.
// strconv.Quote 는 \x7f 같은 JSON 에 없는 이스케이프를 내보냅니다.
func TestUserDataStreamFilter_JSONIsValidJSON(t *testing.T) {
	filter := UserDataStreamFilter{
		Assets:         []string{"A&B", "a<b>c", "del\x7f"},
		EventTypes:     []string{"executionReport"},
		Symbols:        []string{"BTCUSDT"},
		ExecutionTypes: []string{"TRADE"},
	}

	var decoded map[string][]string
	if err := json.Unmarshal([]byte(filter.JSON()), &decoded); err != nil {
		t.Fatalf("JSON() 이 유효한 JSON 이 아닙니다: %v\n%s", err, filter.JSON())
	}
	if got := decoded["a"]; len(got) != 3 || got[0] != "A&B" || got[1] != "a<b>c" || got[2] != "del\x7f" {
		t.Fatalf("a = %q", got)
	}
}

// TestUserDataStreamSubscriber_ReplayResignsWithFreshTimestamp 은 재연결 재전송에서
// 원본 프레임이 그대로 나가지 않고 새 timestamp 와 새 서명으로 다시 만들어지는지 확인합니다.
// 서버는 timestamp 를 recvWindow 로 검증하므로, 원본 재전송은 -1021 거부로 이어집니다.
func TestUserDataStreamSubscriber_ReplayResignsWithFreshTimestamp(t *testing.T) {
	var nowMillis atomic.Int64
	nowMillis.Store(1_700_000_000_000)

	client := NewClient("KEY", "SECRET", withClock(func() time.Time {
		return time.UnixMilli(nowMillis.Load())
	}))
	wsClient := newConnectedTestClient(t)

	subscriber := NewUserDataStreamSubscriber(wsClient, client)

	original, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"BTCUSDT"}})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// 10분 뒤 재연결 상황에서 재전송 페이로드를 만듭니다.
	nowMillis.Add(10 * 60 * 1000)
	replayed, err := subscriber.ReplayTransform(original)
	if err != nil {
		t.Fatalf("ReplayTransform: %v", err)
	}

	if string(replayed) == string(original) {
		t.Fatal("ReplayTransform returned the original bytes; the timestamp and signature would be stale")
	}

	originalTS, originalSig := decodeSubscribeFrame(t, original)
	replayedTS, replayedSig := decodeSubscribeFrame(t, replayed)

	if replayedTS <= originalTS {
		t.Fatalf("replayed timestamp = %d, want > %d", replayedTS, originalTS)
	}
	if replayedSig == originalSig {
		t.Fatal("replayed signature equals the original; it would be rejected once the timestamp moved")
	}

	// 재전송 프레임의 서명이 그 프레임의 timestamp 로 다시 계산한 값과 일치해야 합니다.
	wantSig := hmacSHA256Hex("SECRET",
		fmt.Sprintf("apiKey=KEY&filter=%s&timestamp=%d",
			(&UserDataStreamFilter{Symbols: []string{"BTCUSDT"}}).JSON(), replayedTS))
	if replayedSig != wantSig {
		t.Fatalf("replayed signature = %s, want %s", replayedSig, wantSig)
	}

	// 필터는 그대로 유지돼야 합니다.
	var frame struct {
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(replayed, &frame); err != nil {
		t.Fatalf("unmarshal replayed: %v", err)
	}
	if got := fmt.Sprint(frame.Params["filter"]); !strings.Contains(got, "BTCUSDT") {
		t.Fatalf("replayed filter = %v, want it to still carry BTCUSDT", frame.Params["filter"])
	}
}

// TestUserDataStreamSubscriber_ReplaySkipsUnregistered 는 이 타입으로 등록하지 않은
// 서명 구독을 만료된 바이트로 재전송하지 않는지 확인합니다.
func TestUserDataStreamSubscriber_ReplaySkipsUnregistered(t *testing.T) {
	client := NewClient("KEY", "SECRET")
	subscriber := NewUserDataStreamSubscriber(NewUserDataStreamClient(), client)

	stale, err := UserDataStreamSubscribePayload("other-1", "KEY", "SECRET", 1_700_000_000_000, nil)
	if err != nil {
		t.Fatalf("UserDataStreamSubscribePayload: %v", err)
	}

	if _, err := subscriber.ReplayTransform(stale); err == nil {
		t.Fatal("ReplayTransform must reject a signed subscription it cannot re-sign")
	}
}

// TestUserDataStreamSubscriber_ReplayPassesThroughMarketPayloads 는 계좌 스트림 구독이
// 아닌 페이로드는 재서명 없이 그대로 통과시키는지 확인합니다.
func TestUserDataStreamSubscriber_ReplayPassesThroughMarketPayloads(t *testing.T) {
	subscriber := NewUserDataStreamSubscriber(NewUserDataStreamClient(), NewClient("KEY", "SECRET"))

	market := []byte(`{"method":"SUBSCRIBE","params":["btcusdt@trade"],"id":1}`)
	out, err := subscriber.ReplayTransform(market)
	if err != nil {
		t.Fatalf("ReplayTransform: %v", err)
	}
	if string(out) != string(market) {
		t.Fatalf("market payload = %q, want it unchanged", out)
	}
}

// TestUserDataStreamSubscriber_UnsubscribeForgetsRegistration 는 구독 해제 후에는
// 재전송 대상에서 빠지는지 확인합니다.
func TestUserDataStreamSubscriber_UnsubscribeForgetsRegistration(t *testing.T) {
	wsClient := newConnectedTestClient(t)
	subscriber := NewUserDataStreamSubscriber(wsClient, NewClient("KEY", "SECRET"))

	payload, err := subscriber.Subscribe("acct-1", nil)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if _, err := subscriber.ReplayTransform(payload); err != nil {
		t.Fatalf("ReplayTransform before unsubscribe: %v", err)
	}

	subscriber.Unsubscribe("acct-1", nil)

	if _, err := subscriber.ReplayTransform(payload); err == nil {
		t.Fatal("ReplayTransform must stop re-signing an unsubscribed stream")
	}
}

// newConnectedTestClient 는 실제 로컬 WebSocket 서버에 연결한 클라이언트를 만듭니다.
// Subscribe 는 연결 상태에서만 성공하므로, 가짜 연결이 아니라 실제 연결을 씁니다.
func newConnectedTestClient(t *testing.T) *ws.BaseWsClient {
	t.Helper()

	upgrader := gws.NewUpgrader(&silentPeer{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r)
		if err != nil {
			return
		}
		go conn.ReadLoop()
	}))
	t.Cleanup(server.Close)

	wsClient := ws.NewBaseWsClient("ws"+strings.TrimPrefix(server.URL, "http"),
		ws.WithPingInterval(3600), ws.WithPingTimeout(7200))
	if err := wsClient.Connect(); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() {
		if err := wsClient.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	return wsClient
}

// silentPeer 는 메시지를 읽고 버리는 서버 핸들러입니다.
type silentPeer struct {
	gws.BuiltinEventHandler
}

// decodeSubscribeFrame 은 서명 구독 프레임에서 timestamp 와 signature 를 꺼냅니다.
func decodeSubscribeFrame(t *testing.T, payload []byte) (int64, string) {
	t.Helper()

	var frame struct {
		Params struct {
			Timestamp int64  `json:"timestamp"`
			Signature string `json:"signature"`
		} `json:"params"`
	}
	if err := json.Unmarshal(payload, &frame); err != nil {
		t.Fatalf("unmarshal subscribe frame: %v", err)
	}
	if frame.Params.Timestamp == 0 || frame.Params.Signature == "" {
		t.Fatalf("frame has no timestamp/signature: %s", payload)
	}

	return frame.Params.Timestamp, frame.Params.Signature
}
