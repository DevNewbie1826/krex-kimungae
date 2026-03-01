# krex

`krex`는 Upbit/Bithumb용 Go API 클라이언트입니다. (REST + WebSocket 초안)

## 주요 기능

- `pkg/common`의 `BaseClient`로 요청/응답/인증 공통화
- 거래소별 서명기(`Signer`)와 에러 디코더(`ErrorDecoder`) 분리
- `DoQuery`/`DoBody` 기반의 일관된 요청 인터페이스
- query/body 직렬화 일관성 유지(서명 입력과 전송 파라미터 정합)
- `pkg/ws`의 `BaseWsClient`로 공통 WebSocket 런타임 제공 (초안)

## 디렉터리 구조

```text
.
├── cmd/                    # 실거래소 검증 실행 코드
│   ├── verify_upbit/
│   └── verify_bithumb/
├── pkg/
│   ├── common/             # REST 공통 클라이언트/직렬화/gzipclient
│   ├── upbit/              # Upbit REST API
│   ├── bithumb/            # Bithumb REST API
│   └── ws/                 # WebSocket 공통 런타임(초안)
└── docs/                   # 거래소 API 문서 정리
```

## 요구 사항

- Go 1.26.0+

## 빠른 시작

1) 의존성 설치

```bash
go mod tidy
```

2) 환경 변수 설정

```bash
UPBIT_ACCESS_KEY=...
UPBIT_SECRET_KEY=...
BITHUMB_ACCESS_KEY=...
BITHUMB_SECRET_KEY=...
```

3) 실행

```bash
go run .
```

## 사용 예시

`krex`는 각 거래소별 API를 일관된 패턴으로 제공합니다. 아래는 주요 거래소별 튜토리얼입니다.

### 1. 업비트(Upbit) 사용 예시

#### REST API (잔고 조회 및 매수 주문)

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func main() {
	// 1. 클라이언트 초기화 (옵션으로 Debug 출력 활성화)
	client := upbit.NewClient(
		"YOUR_ACCESS_KEY",
		"YOUR_SECRET_KEY",
		common.WithDebug(os.Stdout), 
	)

	ctx := context.Background()

	// 2. 전체 계좌 잔고 조회
	accounts, err := client.GetAccounts(ctx)
	if err != nil {
		log.Fatalf("잔고 조회 실패: %v", err)
	}
	fmt.Printf("보유 자산 종류: %d개\n", len(accounts))

	// 3. 비트코인(BTC) 시장가 매수 주문 예시
	orderRes, err := client.NewOrder(ctx, &upbit.NewOrderRequest{
		Market:  "KRW-BTC",
		Side:    "bid",   // 매수
		OrdType: "price", // 시장가 매수
		Price:   "50000", // 50,000원 어치 매수
	})
	if err != nil {
		log.Fatalf("주문 실패: %v", err)
	}
	fmt.Printf("주문 접수 완료! UUID: %s, 상태: %s\n", orderRes.Uuid, orderRes.State)
}
```

#### WebSocket (실시간 시세 수신)

```go
package main

import (
	"fmt"
	"log"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

func main() {
	// 1. WebSocket 클라이언트 생성 및 핸들러 등록
	client := ws.NewBaseWsClient(
		"wss://api.upbit.com/websocket/v1",
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			// 바이트 슬라이스는 핸들러 종료 후 반환되므로 복사해서 사용하거나 즉시 파싱해야 합니다.
			raw := append([]byte(nil), ev.Buffer.Bytes()...)
			fmt.Println("수신된 데이터:", string(raw))
		}),
		ws.WithErrorFunc(func(err error) {
			log.Println("WebSocket 에러:", err)
		}),
	)

	// 2. 서버 연결
	if err := client.Connect(); err != nil {
		log.Fatalf("연결 실패: %v", err)
	}
	defer client.Disconnect()

	// 3. 구독 페이로드 전송 (비트코인, 이더리움 현재가)
	payload := []byte(`[{"ticket":"test_ticket"},{"type":"ticker","codes":["KRW-BTC","KRW-ETH"]}]`)
	if err := client.Subscribe(payload); err != nil {
		log.Fatalf("구독 요청 실패: %v", err)
	}

	select {} // 무한 대기
}
```

### 2. 빗썸(Bithumb) 사용 예시

빗썸 클라이언트 사용법 역시 업비트와 구조적으로 완전히 동일합니다.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
)

func main() {
	// 1. 클라이언트 초기화
	client := bithumb.NewClient("YOUR_ACCESS_KEY", "YOUR_SECRET_KEY")
	ctx := context.Background()

	// 2. 잔고 조회
	balance, err := client.GetBalance(ctx, &bithumb.GetBalanceRequest{
		Currency: "BTC", // 특정 코인 자산 조회
	})
	if err != nil {
		log.Fatalf("잔고 조회 실패: %v", err)
	}
	fmt.Printf("BTC 보유량: %s, 주문 가능량: %s\n", balance.AvailableBtc, balance.AvailableKrw)

	// 3. 지정가 매수 주문 예시
	orderRes, err := client.NewOrder(ctx, &bithumb.NewOrderRequest{
		Market: "KRW-BTC",
		Side:   "bid",       // 매수
		Price:  "90000000",  // 90,000,000원
		Volume: "0.01",      // 0.01개 매수
	})
	if err != nil {
		log.Fatalf("빗썸 주문 실패: %v", err)
	}
	fmt.Printf("빗썸 주문 접수 완료! UUID: %s\n", orderRes.Uuid)
}
```

### 3. 신규 거래소 연동 확장 예시 (e.g. Binance)

`krex`는 `BaseClient`와 `BaseWsClient`를 통해 외부 거래소 연동 확장이 매우 쉽습니다. 다음은 **바이낸스(Binance)** REST 및 WebSocket을 연동하는 심플한 구조 예시입니다.

#### Binance REST 클라이언트 구성 예시

```go
package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/DevNewbie1826/krex/pkg/common"
)

// 신규 거래소용 에러 디코더 작성
func binanceErrorDecoder() common.ErrorDecoder {
	return func(r io.Reader, statusCode int) (bool, error) {
		// 바이낸스 에러 포맷 파싱 {"code": -1121, "msg": "Invalid symbol."}
		// 일치하면 true와 커스텀 에러 리턴, 아니면 false 리턴
		return false, nil 
	}
}

func main() {
	// 1. BaseClient를 사용하여 바이낸스 연동 클라이언트 셋업
	client := &common.BaseClient{
		Endpoint: "https://api.binance.com",
		HttpClient: &http.Client{
			Transport: &http.Transport{},
		},
		ErrorDecoder: binanceErrorDecoder(), // 거래소 전용 에러 디코더 주입
		// HMAC 서명이 필요할 경우 Signer 함수 주입 가능
	}

	// 2. REST API 호출
	var result struct {
		Price string `json:"price"`
		Mins  int    `json:"mins"`
	}
	
	// GET /api/v3/avgPrice?symbol=BTCUSDT
	query := map[string]any{"symbol": "BTCUSDT"}
	err := client.DoQuery(context.Background(), http.MethodGet, false, "/api/v3/avgPrice", query, &result)
	
	if err != nil {
		panic(err)
	}
	fmt.Printf("Binance BTCUSDT Avg Price: %s\n", result.Price)
}
```

#### Binance WebSocket 구독 예시

바이낸스의 경우 구독 메시지를 보내는 방식이 다릅니다.

```go
package main

import (
	"fmt"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

func main() {
	// 바이낸스 실시간 시세 스트림 주소
	client := ws.NewBaseWsClient(
		"wss://stream.binance.com:9443/ws",
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			fmt.Println("Binance WS Data:", string(ev.Buffer.Bytes()))
		}),
	)

	_ = client.Connect()
	defer client.Disconnect()

	// 바이낸스 방식의 구독 메시지 전송
	subscribeMsg := []byte(`{
		"method": "SUBSCRIBE",
		"params": ["btcusdt@trade"],
		"id": 1
	}`)
	_ = client.Subscribe(subscribeMsg)

	select {}
}
```

---

### WebSocket 옵션

- `WithPingInterval(seconds)`
- `WithPingTimeout(seconds)`
- `WithHeaderFunc(func() http.Header)`
- `WithPingFunc(func(*gws.Conn) error)`
- `WithErrorFunc(func(error))`
- `WithHandlerFunc(func(*ws.WrappedEvent))`
- `WithWorkerNum(n)`

### 커스텀 Ping 함수 (WithPingFunc)

거래소마다 WebSocket 연결 유지를 위한 Ping 방식이 다릅니다:

| 거래소 | Ping 방식 | 설명 |
|--------|----------|------|
| 업비트/빗썸 | 텍스트 프레임 `"PING"` | 텍스트 메시지로 `"PING"` 전송 |
| 바이낸스 | 표준 WebSocket Ping | 제어 프레임 사용 (`OpcodePing`) |

`WithPingFunc` 옵션으로 거래소에 맞는 커스텀 ping 함수를 주입할 수 있습니다:

```go
package main

import (
	"fmt"
	"log"

	"github.com/DevNewbie1826/krex/pkg/ws"
	"github.com/lxzan/gws"
)

// 업비트/빗썸용 커스텀 ping 함수
func textPingFunc(conn *gws.Conn) error {
	// 업비트/빗썸은 "PING" 텍스트 프레임을 요구
	return conn.WriteMessage(gws.OpcodeText, []byte("PING"))
}

func main() {
	client := ws.NewBaseWsClient(
		"wss://api.upbit.com/websocket/v1",
		ws.WithPingFunc(textPingFunc), // 커스텀 ping 함수 주입
		ws.WithPingInterval(30),       // 30초마다 ping 전송
		ws.WithPingTimeout(90),        // 90초 내 응답 없으면 재연결
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			fmt.Println("수신:", string(ev.Buffer.Bytes()))
		}),
		ws.WithErrorFunc(func(err error) {
			log.Println("에러:", err)
		}),
	)

	if err := client.Connect(); err != nil {
		log.Fatalf("연결 실패: %v", err)
	}
	defer client.Disconnect()

	// 구독 및 대기...
	select {}
}
```

> **참고**: `WithPingFunc`를 지정하지 않으면 기본적으로 표준 WebSocket Ping(`OpcodePing`)을 사용합니다. 바이낸스는 기본 설정으로도 동작하지만, 업비트/빗썸은 반드시 커스텀 ping 함수를 주입해야 연결이 유지됩니다.

### ConnectContext(ctx)

- 기존 `Connect()`는 그대로 사용할 수 있습니다(하위 호환 유지).
- `ConnectContext(ctx)`를 사용하면 `ctx` deadline 기준으로 connect 시도 시간이 제한됩니다.
- deadline이 있으면 내부적으로 `HandshakeTimeout`과 dial timeout이 남은 시간으로 clamp됩니다.
- deadline이 이미 지났으면 즉시 `context.DeadlineExceeded`를 반환합니다.
- `WithClientOptionMutator`는 계속 동작하지만, `ctx` deadline 상한은 우회할 수 없습니다.

예시:

```go
ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()

if err := client.ConnectContext(ctx); err != nil {
	panic(err)
}
```

### WebSocket 에러 처리 포인트

- `ErrSendQueueFull`: 송신 큐가 가득 참
- `ErrClosed`: 연결이 아직 없거나 끊긴 상태에서 송신 시도
- `ErrStopped`: `Disconnect()` 이후 송신 시도

### Send vs Subscribe

- `Send(payload)`: 즉시 1회 송신만 수행합니다. replay 대상에 등록하지 않습니다.
- `Subscribe(payload)`: 즉시 송신 후 replay 대상에 등록합니다. 동일 payload는 dedupe되어 1회만 replay됩니다.
- `Unsubscribe(payload)`: replay 대상에서 제거합니다. 제거 성공 시 `true`를 반환합니다.
- 재시도/영속화 정책은 라이브러리가 강제하지 않으며, 호출 측에서 결정합니다.

### 어댑터 없이 사용

- 현재는 공통 런타임(`BaseWsClient`)만 유지하고, stream subscription payload는 호출 측에서 직접 구성해 `Subscribe`로 전달합니다.

### Soak Test (overnight)

- 목적: 장시간 수신 안정성 + 장애 주입(`ping_error` 또는 `toxiproxy`) 검증
- 실행 스크립트: `scripts/soak_ws.sh`
- 산출 로그: `.sisyphus/evidence/soak/<RUN_ID>/`

실행 예시:

```bash
SOAK_EXCHANGE=upbit SOAK_DURATION=8h SOAK_FAULT_MODE=ping_error scripts/soak_ws.sh
```

```bash
SOAK_EXCHANGE=upbit SOAK_DURATION=8h SOAK_FAULT_MODE=toxiproxy scripts/soak_ws.sh
```

주요 환경변수:

- `SOAK_EXCHANGE`: `upbit` | `bithumb`
- `SOAK_DURATION`: 예) `8h`, `2h30m`
- `SOAK_MARKETS`: 예) `KRW-BTC,KRW-ETH`
- `SOAK_FAULT_MODE`: `ping_error` | `toxiproxy` | `none`
- `SOAK_FAULT_INTERVAL`: 기본 `5m`
- `SOAK_FAULT_DURATION`: 기본 `20s`
- `SOAK_PING_INTERVAL_SEC`: 기본 `10`
- `SOAK_PING_TIMEOUT_SEC`: 기본 `45`
- `SOAK_LOG_EVERY`: 상태 로그 주기 (기본 `30s`)
- `SOAK_PING_TEXT`: 커스텀 텍스트 ping payload (예: `PING`)
- `SOAK_TOXIPROXY_ADDR`: toxiproxy listen 주소 (기본: 자동 `127.0.0.1:<SOAK_TOXI_LISTEN_PORT>`)
- `SOAK_TLS_SERVER_NAME`: TLS SNI override (기본: `SOAK_URL` 호스트)
- `SOAK_TLS_INSECURE_SKIP_VERIFY`: TLS 검증 우회 여부 (기본 `false`)
- `SOAK_TOXI_LISTEN_PORT`: toxiproxy listen 포트 (기본 `8666`)
- `SOAK_TOXI_CONTROL_PORT`: toxiproxy API 포트 (기본 `8474`)
- `SOAK_TOXI_UPSTREAM`: upstream override (예: `api.upbit.com:443`)

생성 파일:

- `runner.log`: JSON lines 실행 로그
- `fault.log`: toxiproxy 장애 주입 로그 (`SOAK_FAULT_MODE=toxiproxy`일 때)
- `summary.json`: 최종 집계
- `meta.env`: 실행 파라미터 스냅샷
- `result.txt`: READY/BLOCKED + 경로

## 공통 클라이언트 설계

- `DoQuery(ctx, method, auth, path, params, result)`
  - query 파라미터 요청
- `DoBody(ctx, method, auth, path, params, result)`
  - JSON body 요청
- `Signer`
  - `func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error`
- `ErrorDecoder`
  - `func(r io.Reader, statusCode int) (matched bool, err error)`
- `Option`
  - `func(*BaseClient)`
- `WithDebug(io.Writer)`
  - debug 활성화 시 요청/응답 정보를 지정 writer로 출력

## 검증 커맨드

```bash
# 전체 테스트
go test ./... -count=1

# 패키지 단위 테스트
go test ./pkg/common ./pkg/upbit ./pkg/bithumb -count=1

# 실행 엔트리포인트 컴파일 체크
go test ./cmd/verify_upbit ./cmd/verify_bithumb -count=1

# 전체 빌드
go build -buildvcs=false ./...
```

## 추가 문서

- Upbit 문서: `docs/upbit/`
- Bithumb 문서: `docs/bithumb/`
