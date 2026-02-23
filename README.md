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

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

func main() {
	client := upbit.NewClient(
		"YOUR_ACCESS_KEY",
		"YOUR_SECRET_KEY",
		common.WithDebug(os.Stdout), // 선택: 요청/응답 debug 출력
	)

	accounts, err := client.GetAccounts(context.Background())
	if err != nil {
		panic(err)
	}

	fmt.Println("accounts:", len(accounts))
}
```

### REST Debug 옵션 (선택)

- `WithDebug(io.Writer)`를 지정하면 REST 요청/응답 정보가 출력됩니다.
- 지정하지 않으면 기존과 동일하게 출력 없이 동작합니다.

```go
client := upbit.NewClient(
	"YOUR_ACCESS_KEY",
	"YOUR_SECRET_KEY",
	common.WithDebug(os.Stdout),
)
```

## WebSocket 사용법 (얇게)

아래는 `pkg/ws`를 **어댑터 없이 최소 코드로** 사용하는 예시입니다.

```go
package main

import (
	"fmt"
	"log"

	"github.com/DevNewbie1826/krex/pkg/ws"
)

func main() {
	client := ws.NewBaseWsClient(
		"wss://api.upbit.com/websocket/v1",
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			// 핸들러 종료 후 버퍼가 반환되므로, 비동기 보관이 필요하면 복사해서 사용
			raw := append([]byte(nil), ev.Buffer.Bytes()...)
			fmt.Println(string(raw))
		}),
		ws.WithErrorFunc(func(err error) {
			log.Println("ws error:", err)
		}),
	)

	if err := client.Connect(); err != nil {
		panic(err)
	}
	defer client.Disconnect()

	payload := []byte(`[ {"ticket":"example"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); err != nil {
		panic(err)
	}

	_ = client.Unsubscribe(payload)

	select {}
}
```

### WebSocket 옵션

- `WithPingInterval(seconds)`
- `WithPingTimeout(seconds)`
- `WithHeaderFunc(func() http.Header)`
- `WithPingFunc(func(*gws.Conn) error)`
- `WithErrorFunc(func(error))`
- `WithHandlerFunc(func(*ws.WrappedEvent))`
- `WithWorkerNum(n)`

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
