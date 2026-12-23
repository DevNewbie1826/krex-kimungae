package binance

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

const (
	// StreamBaseURL 은 시세 스트림 엔드포인트입니다. (combined: /stream?streams=..., raw: /ws/<name>)
	StreamBaseURL = "wss://stream.binance.com:9443"
	// MarketDataOnlyStreamURL 은 시세 전용 엔드포인트입니다(사용자 데이터 스트림 불가).
	MarketDataOnlyStreamURL = "wss://data-stream.binance.vision"
	// WsApiBaseURL 은 요청/응답형 WebSocket API 엔드포인트입니다.
	WsApiBaseURL = "wss://ws-api.binance.com:443/ws-api/v3"
	// WsApiTestnetBaseURL 은 테스트넷 WebSocket API 엔드포인트입니다.
	WsApiTestnetBaseURL = "wss://ws-api.testnet.binance.vision/ws-api/v3"
)

// 스트림 이름 생성기는 Binance 규칙(심볼 소문자, "<symbol>@<stream>")을 따릅니다.

// AggTradeStream 은 집계 체결 스트림 이름을 만듭니다. (예: btcusdt@aggTrade)
func AggTradeStream(symbol string) string { return streamName(symbol, "aggTrade") }

// TradeStream 은 개별 체결 스트림 이름을 만듭니다. (예: btcusdt@trade)
func TradeStream(symbol string) string { return streamName(symbol, "trade") }

// KlineStream 은 캔들 스트림 이름을 만듭니다. (예: btcusdt@kline_1m)
func KlineStream(symbol, interval string) string {
	return streamName(symbol, "kline_"+interval)
}

// MiniTickerStream 은 24시간 미니 티커 스트림 이름을 만듭니다. (예: btcusdt@miniTicker)
func MiniTickerStream(symbol string) string { return streamName(symbol, "miniTicker") }

// TickerStream 은 24시간 티커 스트림 이름을 만듭니다. (예: btcusdt@ticker)
func TickerStream(symbol string) string { return streamName(symbol, "ticker") }

// BookTickerStream 은 최우선 호가 스트림 이름을 만듭니다. (예: btcusdt@bookTicker)
func BookTickerStream(symbol string) string { return streamName(symbol, "bookTicker") }

// PartialDepthStream 은 부분 호가 스트림 이름을 만듭니다. (levels: 5, 10, 20)
func PartialDepthStream(symbol string, levels int) string {
	return streamName(symbol, fmt.Sprintf("depth%d", levels))
}

// DiffDepthStream 은 증분 호가 스트림 이름을 만듭니다. (예: btcusdt@depth@100ms)
func DiffDepthStream(symbol, updateSpeed string) string {
	name := streamName(symbol, "depth")
	if updateSpeed == "" {
		return name
	}
	return name + "@" + updateSpeed
}

// AllMarketMiniTickersStream 은 전체 심볼 미니 티커 스트림 이름입니다.
// (web-socket-streams.md:506 — 유일하게 문서화된, 창(window) 없는 배열 스트림)
const AllMarketMiniTickersStream = "!miniTicker@arr"

// AllMarketTickersStream 은 전체 심볼 롤링 윈도우 티커 스트림 이름을 만듭니다.
// 문서화된 이름은 !ticker_<windowSize>@arr 이고 windowSize 는 1h, 4h, 1d 입니다.
// (web-socket-streams.md:621) 창을 지정하지 않은 "!ticker@arr" 는 문서에 없고,
// 실제로 연결은 되지만 데이터가 오지 않습니다.
func AllMarketTickersStream(windowSize string) (string, error) {
	switch windowSize {
	case "1h", "4h", "1d":
		return "!ticker_" + windowSize + "@arr", nil
	}

	return "", fmt.Errorf("지원하지 않는 windowSize 입니다: %q (1h, 4h, 1d 중 하나)", windowSize)
}

func streamName(symbol, suffix string) string {
	return strings.ToLower(symbol) + "@" + suffix
}

// MarketStreamURL 은 combined/raw 스트림 URL 을 만듭니다.
// combined=true 이면 /stream?streams=a/b, false 이면 /ws/<첫 스트림> 입니다(raw 는 1개만 가능).
func MarketStreamURL(streams []string, combined bool) string {
	if len(streams) == 0 {
		return StreamBaseURL
	}

	if !combined {
		return StreamBaseURL + "/ws/" + escapeStreamPath(streams[0])
	}

	return StreamBaseURL + "/stream?streams=" + escapeStreamPath(streams...)
}

// MarketStreamURLWithBase 는 엔드포인트를 직접 지정해 스트림 URL 을 만듭니다(테스트넷 등).
func MarketStreamURLWithBase(baseURL string, streams []string, combined bool) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if len(streams) == 0 {
		return baseURL
	}
	if !combined {
		return baseURL + "/ws/" + escapeStreamPath(streams[0])
	}

	return baseURL + "/stream?streams=" + escapeStreamPath(streams...)
}

// escapeStreamPath 는 스트림 이름을 URL 경로 규칙으로 이스케이프합니다.
// '@' 와 '/' 구분자는 유지하고 비ASCII 문자는 %XX 로 인코딩합니다.
// 전체 시장 스트림 이름의 '!' 는 기존 ASCII 출력을 그대로 유지하도록 되돌립니다.
func escapeStreamPath(streams ...string) string {
	escaped := (&url.URL{Path: "/" + strings.Join(streams, "/")}).EscapedPath()
	return strings.ReplaceAll(escaped[1:], "%21", "!")
}

// SubscribePayload 는 SUBSCRIBE 요청 JSON 을 만듭니다. (ws.Subscribe 로 전송)
func SubscribePayload(id any, streams []string) ([]byte, error) {
	return streamControlPayload("SUBSCRIBE", id, streams)
}

// UnsubscribePayload 는 UNSUBSCRIBE 요청 JSON 을 만듭니다.
func UnsubscribePayload(id any, streams []string) ([]byte, error) {
	return streamControlPayload("UNSUBSCRIBE", id, streams)
}

func streamControlPayload(method string, id any, streams []string) ([]byte, error) {
	if len(streams) == 0 {
		return nil, errMissing("streams")
	}

	idJSON, err := marshalControlID(id)
	if err != nil {
		return nil, err
	}

	return []byte(fmt.Sprintf(`{"method":%q,"params":[%s],"id":%s}`,
		method, quotedList(streams), idJSON)), nil
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(quoted, ",")
}

func marshalControlID(id any) (string, error) {
	if id == nil {
		return "null", nil
	}

	switch v := id.(type) {
	case int:
		return fmt.Sprintf("%d", v), nil
	case int64:
		return fmt.Sprintf("%d", v), nil
	case string:
		return fmt.Sprintf("%q", v), nil
	default:
		return "", fmt.Errorf("스트림 요청 id 는 int/int64/string 이어야 합니다 (받은 타입: %T)", id)
	}
}

// NewMarketStreamClient 는 시세 스트림용 WebSocket 클라이언트를 만듭니다.
// Binance 서버는 20초마다 ping 프레임을 보내고, gws 가 자동으로 pong 을 응답합니다.
// 소비 측에서 Connect → Subscribe 순서로 사용하고, 종료 시 Disconnect 하세요.
func NewMarketStreamClient(streamURL string, opts ...ws.Option) *ws.BaseWsClient {
	if streamURL == "" {
		streamURL = StreamBaseURL
	}

	return ws.NewBaseWsClient(streamURL, opts...)
}
