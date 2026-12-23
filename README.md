# krex

`krex`는 Upbit/Bithumb/Binance용 Go API 클라이언트입니다. (REST + WebSocket 초안)

## 주요 기능

- `pkg/common`의 `BaseClient`로 요청/응답/인증 공통화
- 거래소별 서명기(`Signer`)와 에러 디코더(`ErrorDecoder`) 분리
- `DoQuery`/`DoBody` 기반의 일관된 요청 인터페이스
- query/body 직렬화 일관성 유지(서명 입력과 전송 파라미터 정합)
- `pkg/ws`의 `BaseWsClient`로 공통 WebSocket 런타임 제공 (초안)
- `pkg/binance`는 HMAC-SHA256 서명(SIGNED 엔드포인트)과 신형 계좌 스트림(`userDataStream.subscribe.signature`) 지원

## 디렉터리 구조

```text
.
├── main.go                 # 루트 실행 예제 (go run ., 반복 잔고 조회)
├── cmd/                    # 실거래소 검증 실행 코드
│   ├── verify_upbit/
│   ├── verify_bithumb/
│   ├── verify_binance/
│   ├── markets/            # 업비트 현물 × 바이낸스 선물 공동상장 조회
│   └── soak_ws/            # WebSocket soak 테스트 러너
├── auth_check/             # 실호출 인증·서명 검증 러너
├── pkg/
│   ├── common/             # REST 공통 클라이언트/직렬화/gzipclient
│   ├── upbit/              # Upbit REST API
│   ├── bithumb/            # Bithumb REST API
│   ├── binance/            # Binance REST API + 시세/계좌 스트림 헬퍼
│   └── ws/                 # WebSocket 공통 런타임(초안)
└── docs/                   # 거래소 API 문서 (미배포, gitignore 처리된 참고 자료)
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
BINANCE_API_KEY=...
BINANCE_SECRET_KEY=...
```

3) 실행

```bash
go run .
```

루트 `main.go`는 세 거래소의 잔고 조회(`GetAccounts`)를 반복 실행하는 읽기 전용 예제입니다. 실주문을 포함하는 검증 러너는 아래 "검증 커맨드" 섹션을 참고하세요.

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

빗썸 클라이언트 사용법 역시 업비트와 구조적으로 동일합니다.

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

	// 2. 전체 계좌 잔고 조회
	accounts, err := client.GetAccounts(ctx)
	if err != nil {
		log.Fatalf("잔고 조회 실패: %v", err)
	}
	for _, acc := range accounts {
		fmt.Printf("자산: %s, 주문 가능: %s, 묶인 수량: %s\n", acc.Currency, acc.Balance, acc.Locked)
	}

	// 3. 지정가 매수 주문 예시
	orderRes, err := client.PlaceOrder(ctx, bithumb.PlaceOrderRequest{
		Market:    "KRW-BTC",
		Side:      bithumb.SideBid,        // 매수
		OrderType: bithumb.OrderTypeLimit, // 지정가
		Price:     "90000000",             // 90,000,000원
		Volume:    "0.01",                 // 0.01개 매수
	})
	if err != nil {
		log.Fatalf("빗썸 주문 실패: %v", err)
	}
	fmt.Printf("빗썸 주문 접수 완료! OrderID: %s\n", orderRes.OrderId)
}
```

### 3. Binance (REST + WebSocket)

`pkg/binance`는 Upbit/Bithumb과 같은 형태로 `common.BaseClient`/`ws.BaseWsClient`를 재사용합니다.
서명 방식만 Binance 규칙(HMAC-SHA256, 쿼리 문자열 서명)으로 다릅니다.

#### REST 호출

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func main() {
	client := binance.NewClient(os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_SECRET_KEY"))
	ctx := context.Background()

	// 공개 API (서명 불필요)
	tickers, err := client.ListTickers(ctx, &binance.ListTickersRequest{Symbol: "BTCUSDT"})
	if err != nil {
		panic(err)
	}
	fmt.Printf("BTCUSDT: %s\n", tickers[0].LastPrice)

	// 서명 API (SIGNED)
	accounts, err := client.GetAccounts(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Printf("보유 자산 종류: %d개\n", len(accounts))

	// 주문 규칙(tickSize/stepSize/minNotional) — 주문 전 필수 확인
	rules, err := client.ListSymbolRules(ctx, []string{"BTCUSDT"})
	if err != nil {
		panic(err)
	}
	fmt.Printf("stepSize=%s\n", rules[0].StepSize)
}
```

`binance.NewFuturesClient`는 USDⓈ-M 선물(`fapi.binance.com`) 전용 클라이언트입니다. 스팟 `Client`와 타입이 분리되어 있어 스팟 경로를 선물 엔드포인트로 잘못 호출할 수 없고, 서명기와 에러 디코더는 스팟과 공유합니다.

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func main() {
	ctx := context.Background()
	client := binance.NewFuturesClient(
		os.Getenv("BINANCE_API_KEY"),
		os.Getenv("BINANCE_SECRET_KEY"),
	)

	// 선물 거래 규칙·심볼 전체 조회 (GET /fapi/v1/exchangeInfo, 가중치 1)
	info, err := client.GetExchangeInfo(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Printf("선물 심볼 %d개, 증거금 자산 %d개\n", len(info.Symbols), len(info.Assets))

	// 무기한 선물만 추리기 (분기물 CURRENT_QUARTER/NEXT_QUARTER 제외)
	perpetuals, err := client.ListPerpetuals(ctx)
	if err != nil {
		panic(err)
	}
	for _, p := range perpetuals {
		if p.Symbol != "BTCUSDT" {
			continue
		}
		fmt.Printf("%s: %s/%s %s (margin=%s)\n", p.Symbol, p.BaseAsset, p.QuoteAsset, p.ContractType, p.MarginAsset)
		for _, f := range p.Filters {
			if f.FilterType == "PRICE_FILTER" {
				fmt.Printf("tickSize=%s\n", f.TickSize)
			}
		}
	}
}
```

`fapi`의 `exchangeInfo`는 `symbol`/`symbols`/`contractType` 같은 필터 파라미터를 무시하고 항상 전체 심볼을 반환하므로, 클라이언트는 파라미터 없이 호출하고 필터링은 호출 측에서 합니다. 선물 필터는 스팟과 이름이 다릅니다: 최소 주문 금액은 `NOTIONAL`이 아니라 `MIN_NOTIONAL`의 `notional` 필드이고, 호가 상·하한은 `PERCENT_PRICE`의 `multiplierUp`/`multiplierDown` 배수로 제한됩니다. 서명 요청 전에는 `client.SyncTime(ctx)`로 오프셋을 보정하세요(`GET /fapi/v1/time`).

주문은 Upbit과 동일하게 `ord_type` 대신 `Type`/`TimeInForce`를 씁니다.

```go
res, err := client.NewOrder(ctx, &binance.NewOrderRequest{
	Symbol:      "BTCUSDT",
	Side:        binance.SideBuy,
	Type:        binance.OrderTypeLimit,
	TimeInForce: binance.TimeInForceGTC,
	Quantity:    "0.001",
	Price:       "50000",
})
```

`TestOrder`는 실제 주문 없이 서명/파라미터 검증만 수행합니다(`POST /api/v3/order/test`).
주문과 출금은 라이브러리가 자동 재시도하지 않습니다.

#### 공동상장 마켓 조회 (`cmd/markets`)

업비트 현물(`GET /v1/market/all`)과 바이낸스 USDⓈ-M 무기한 선물(`GET /fapi/v1/exchangeInfo`)을 각각 조회해 기초자산 기준 공동상장 목록을 출력합니다. 두 엔드포인트 모두 공개 API라 키 없이 실행됩니다. `-interval`을 주면 그 주기로 반복 갱신합니다.

```bash
go run ./cmd/markets              # 한 번 조회
go run ./cmd/markets -interval 1h # 1시간마다 갱신 (Ctrl+C 종료)
```

```text
업비트 페어: 879개 (기초자산 361개)
바이낸스 USDⓈ-M 무기한(거래 중): 804개
공동상장 기초자산: 261개
  0G         0GUSDT         KRW-0G
  1INCH      1INCHUSDT      KRW-1INCH
  ...
```

기초자산당 한 줄만 출력하며, 바이낸스 계약은 `USDT` > `USDC` 순, 업비트 마켓은 `KRW` > `USDT` > `BTC` 순으로 고릅니다. 분기물(`CURRENT_QUARTER`/`NEXT_QUARTER`)과 거래 중이 아닌 심볼(`SETTLING` 등)은 제외합니다. 업비트에는 선물 마켓이 없으므로 업비트 쪽은 현물 페어가 기준입니다.

#### WebSocket

시세 스트림은 combined 방식 URL에 스트림 이름을 실어 보내므로 구독 메시지가 필요 없습니다.

```go
client := binance.NewMarketStreamClient(binance.MarketStreamURL([]string{
	binance.TradeStream("BTCUSDT"),
	binance.BookTickerStream("BTCUSDT"),
}, true))
defer client.Disconnect()

if err := client.Connect(); err != nil {
	panic(err)
}
```

계좌 스트림은 **listenKey를 쓰지 않습니다**. Binance는 Spot REST listenKey 엔드포인트
(`POST/PUT/DELETE /api/v3/userDataStream`)를 폐지하고, WebSocket API의 서명 구독으로 대체했습니다.

서명 구독에는 `timestamp`가 들어가고 서버는 `recvWindow`로 이를 검증합니다. 재연결하면
ws는 등록된 페이로드를 **바이트 그대로** 재전송하므로, 직접 만든 페이로드를 `Subscribe`에
넘기면 만료된 timestamp가 전송되어 `-1021`로 거부됩니다. `UserDataStreamSubscriber`가
재전송 직전에 같은 id로 다시 서명해 이 문제를 없앱니다.

```go
package main

import (
	"context"
	"os"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/ws"
)

func main() {
	client := binance.NewClient(os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_SECRET_KEY"))
	ctx := context.Background()

	// 1. 서버 시각 오프셋 보정 (로컬 시계가 틀어졌을 때 -1021 방지)
	if _, err := client.SyncTime(ctx); err != nil {
		panic(err)
	}

	wsClient := binance.NewUserDataStreamClient(
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			// ev.Buffer는 핸들러 반환 후 풀에 반환됩니다. 보관하려면 복사하세요.
			data := append([]byte(nil), ev.Buffer.Bytes()...)
			_ = data // 여기서 실제 처리 (예: JSON 디코딩)
		}),
	)
	defer wsClient.Disconnect()

	if err := wsClient.Connect(); err != nil {
		panic(err)
	}

	subscriber := binance.NewUserDataStreamSubscriber(wsClient, client)
	if _, err := subscriber.Subscribe(
		"req-1",
		nil, // 또는 &binance.UserDataStreamFilter{EventTypes: []string{"executionReport"}}
	); err != nil {
		panic(err)
	}

	// 핸들러가 이벤트를 처리하는 동안 프로그램이 종료되지 않게 대기합니다.
	select {}
}
```

수신한 제어 응답은 `binance.ParseUserDataStreamResponse`로 파싱합니다.
구독 해제는 `subscriber.Unsubscribe("req-1", nil)`을 사용합니다.

### 운영 시 주의사항

- **WebSocket 핸들러**: 이벤트는 ants 워커 풀(기본 16개)에서 병렬 처리되므로 메시지 순서가 보장되지 않습니다. 순서가 필요하면 호출 측에서 메시지의 순서 정보로 재정렬하세요.
- **이벤트 수명**: `WrappedEvent.Buffer`는 핸들러 반환 후 풀에 반환되므로 보관하려면 복사하세요. 핸들러 안에서 `WrappedEvent.Release()`를 직접 호출하지 마세요. 재사용된 객체가 이중 반환되어 다른 메시지가 유실될 수 있습니다(기존 실험에서는 6000건 중 426건 유실).
- **종료**: `NewBaseWsClient`는 전역 시계 참조를 얻으므로 연결 성공 여부와 관계없이 사용이 끝나면 `Disconnect()`를 호출하세요. `StopGlobalClock()`을 직접 호출하면 다른 클라이언트의 하트비트에 영향을 줄 수 있습니다. 종료 반환 후에도 이미 큐에 들어간 이벤트(큐 용량 8192개)의 핸들러가 실행될 수 있습니다.
- **오류 출력**: 고빈도 피드에서는 `WithErrorFunc`를 설정하세요. 설정하지 않으면 이벤트 큐 초과로 버려진 이벤트마다 `log.Println`이 호출됩니다. 재연결 모니터의 연결 및 재구독 오류 로그는 `WithErrorFunc`와 무관하게 표준 로거(기본 stderr)로 출력됩니다.
- **REST 요청**: 기본 타임아웃이 없으므로 호출마다 데드라인이 있는 `context`를 전달하세요. 주문과 출금은 라이브러리가 자동 재시도하지 않습니다. 응답을 받지 못했다면 재요청 전에 조회로 처리 여부를 확인하세요.
- **2xx 응답 파싱 오류**: 2xx 응답에서 난 파싱 오류는 거절이 아니라 '모름'입니다. 주문이나 출금을 다시 넣기 전에 조회로 확인해 주세요.
- **gzip 직접 사용**: `gzipclient.New`의 `RoundTrip`은 요청의 `Accept-Encoding` 헤더가 없으면 추가합니다. gzip 본문을 해제할 때 응답의 `Content-Length` 헤더는 제거되지만, 서버가 압축 길이를 제공했다면 응답의 `ContentLength` 값은 그대로 남습니다.
- **성능 설정**: PGO는 소비자 프로그램 빌드 시, `GOGC`와 `GOMEMLIMIT`은 소비자 프로그램 실행 환경에서 설정합니다.

### WebSocket 옵션

- `WithPingInterval(seconds)`
- `WithPingTimeout(seconds)`
- `WithHeaderFunc(func() http.Header)`
- `WithPingFunc(func(*gws.Conn) error)`
- `WithErrorFunc(func(error))`
- `WithHandlerFunc(func(*ws.WrappedEvent))`
- `WithWorkerNum(n)`

### 제어 콜백과 Recovery 훅 (gws v1.10.2)

`WithClientOptionMutator`로 `gws.ClientOption.Recovery`를 설정하는 경우, gws v1.10.2부터 호출 계약이 달라집니다.

- **Recovery를 설정하지 않은 기본 사용자는 이 항목의 영향을 받지 않습니다.** gws의 기본 `Recovery`는 빈 함수(`func(logger Logger) {}`)라 `recover()`를 호출하지 않습니다. 제어 콜백에서 발생한 panic은 이전과 동일하게 전파됩니다.
- **Recovery를 설정한 사용자는 호출 횟수가 늘어납니다.** gws v1.8.9는 `OnPing`/`OnPong`을 직접 호출했지만, v1.10.2는 제어 콜백 디스패치를 `defer Recovery(...)`로 감쌉니다. 따라서 panic이 없는 정상 트래픽에서도 훅이 호출됩니다. 훅이 호출 자체를 집계하거나 부작용을 일으킨다면 조정이 필요합니다.
- **Close 훅 호출은 상대가 보낸 Close 프레임에 한정되지 않습니다.** 읽기 오류(EOF, 프로토콜 오류)나 로컬 종료로 읽기 루프가 끝날 때도 같은 경로를 지납니다.
- **훅을 지정하는 것만으로는 panic이 복구되지 않습니다.** `ClientOption.Recovery`는 임의의 함수이고, gws는 그 함수를 defer로 호출할 뿐 따로 복구 처리를 덧붙이지 않습니다. 따라서 `recover()`를 직접 호출하지 않는 훅(예: 호출 횟수만 집계하거나 로그만 남기는 훅)은 기본 빈 함수와 마찬가지로 panic을 그대로 전파시킵니다. 복구하려면 gws가 제공하는 `gws.Recovery`를 지정하거나, `recover()`를 직접 호출하는 훅을 직접 작성하세요.

또한 v1.10.2는 프로토콜 검증을 강화했습니다. 제어 프레임의 모든 RSV 비트, 연속 프레임의 RSV1, 모든 프레임의 RSV2/RSV3이 거부되고, 64비트 프레임 길이의 최상위 비트를 검사합니다. v1.8.9는 RSV 비트 거부를 압축이 꺼진 연결에서만 적용했으므로, 새 제한은 압축을 협상한 연결에도 적용됩니다. RFC 6455를 따르는 서버에는 영향이 없지만, 규격을 위반하는 서버와는 연결이 끊길 수 있습니다.

핸드셰이크 타임아웃 시 goroutine이 누수되던 문제도 함께 수정되었습니다.

### 노출된 *gws.Conn을 직접 쓰는 경우 (gws v1.10.2)

`WithPingFunc(func(*gws.Conn) error)`는 실제 연결 객체를 그대로 넘기므로, 사용자는 `Writev`·`WritevAsync`·`WriteFile` 같은 gws 메서드를 직접 호출할 수 있습니다. 이 경로에서 v1.10.2의 동작이 달라집니다.

- **`Writev`와 `WritevAsync`는 더 이상 텍스트 UTF-8을 검증하지 않습니다.** v1.8.9는 `CheckUtf8Enabled`가 켜져 있으면 모든 슬라이스를 검사해 잘못된 텍스트에 `ErrTextEncoding`을 반환했지만, v1.10.2는 버퍼 목록을 받으면 검증을 건너뜁니다. 잘못된 UTF-8이 그대로 전송되어 판정이 상대 서버로 넘어가며, 반대로 슬라이스 경계에서 잘려 있던 정상 UTF-8은 더 이상 거부되지 않습니다. 검증이 필요하면 호출 측에서 직접 확인하거나 `WriteMessage`를 사용하세요. **일반 `Send`는 `WriteMessage`를 사용하므로 영향받지 않습니다.**
- **비압축 `WriteFile`은 세그먼트를 채운 뒤 보냅니다.** v1.8.9는 `Reader.Read`가 돌려준 조각마다 프레임을 냈지만, v1.10.2는 `io.ReadFull`로 128 KiB를 채우거나 EOF에 도달할 때까지 모읍니다. 짧은 읽기를 반복하는 스트리밍 리더는 첫 출력까지 지연이 늘고 프레임 경계가 달라집니다. `WriteMaxPayloadSize`를 128 KiB보다 작게 설정했다면, 예전에는 통과하던 짧은 조각들이 하나의 과대 세그먼트가 되어 `ErrMessageTooLarge`를 반환할 수 있습니다.

### 커스텀 세션 저장소를 쓰는 경우 (gws v1.10.2)

기본 세션 저장소(`smap`)는 바뀜지 않았으므로 대부분의 사용자는 영향이 없습니다. `WithClientOptionMutator`로 `ClientOption.NewSession`을 지정해 `gws.ConcurrentMap`을 선택한 경우에만 해당합니다.

- 생성자에서 크기 인자가 사라졌고(`NewConcurrentMap[K, V]()`), `GetSharding`과 제네릭 `Map`·`NewMap` API가 제거되었습니다.
- 내부 구현이 샤딩 맵에서 `sync.Map`으로 바뀌어 순회·콜백 의미가 달라졌습니다.
- `V`가 `any`인 상태에서 nil 인터페이스 값을 저장한 뒤 `Load`나 `Range`를 호출하면 타입 단언에서 panic이 발생할 수 있습니다. 예전 구현은 저장된 nil을 그대로 돌려주었습니다.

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

> **참고**: 매 주기 커스텀 ping 함수가 있으면 먼저 호출하고, 성공하면 표준 WebSocket Ping(`OpcodePing`)도 송신 큐에 넣습니다. 커스텀 함수가 없어도 표준 Ping을 보냅니다. 바이낸스는 기본 설정으로도 동작하지만, 업비트/빗썸은 반드시 커스텀 ping 함수를 주입해야 연결이 유지됩니다.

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
- 실행: `go run ./cmd/soak_ws` (`SOAK_SUMMARY_FILE` 필수)
- 산출물: 표준 출력의 JSON lines 실행 로그 + `SOAK_SUMMARY_FILE`에 기록되는 최종 집계 JSON

실행 예시:

```bash
SOAK_SUMMARY_FILE=/tmp/soak_summary.json SOAK_EXCHANGE=upbit SOAK_DURATION=8h SOAK_FAULT_MODE=ping_error go run ./cmd/soak_ws
```

```bash
SOAK_SUMMARY_FILE=/tmp/soak_summary.json SOAK_EXCHANGE=upbit SOAK_DURATION=8h SOAK_FAULT_MODE=toxiproxy SOAK_TOXIPROXY_ADDR=127.0.0.1:8666 go run ./cmd/soak_ws
```

`toxiproxy` 모드는 프록시와 장애 주입을 모두 외부에서 준비해야 합니다. 위 Upbit 예시 기준으로 `127.0.0.1:8666`에서 listen하고 upstream이 `api.upbit.com:443`인 TCP 프록시를 먼저 띄워야 하고, 장애 주입/해제도 별도의 외부 컨트롤러가 수행해야 합니다. 러너는 프록시를 프로비저닝하지 않고 toxiproxy 장애 API도 호출하지 않으며, `SOAK_TOXIPROXY_ADDR`로의 다이얼/TLS 설정만 교체합니다. 러너가 자체 장애 인젝터(`runFaultInjector`)를 시작하는 모드는 `ping_error`입니다. 따라서 `SOAK_FAULT_INTERVAL`/`SOAK_FAULT_DURATION`과 `fault_window_start/end` 이벤트는 `ping_error` 모드의 내부 장애 구간에만 해당하며, `toxiproxy` 모드의 장애 구간은 외부 컨트롤러가 결정합니다.

주요 환경변수:

- `SOAK_SUMMARY_FILE`: 최종 집계 JSON을 쓸 파일 경로 (필수, 미설정 시 종료)
- `SOAK_EXCHANGE`: `upbit` | `bithumb` (기본 `upbit`)
- `SOAK_URL`: WebSocket URL override. 미설정 시 거래소별 기본값 사용
  - `upbit`: `wss://api.upbit.com/websocket/v1`
  - `bithumb`: `wss://ws-api.bithumb.com/websocket/v1`
- `SOAK_DURATION`: 예) `8h`, `2h30m` (기본 `8h`)
- `SOAK_MARKETS`: 예) `KRW-BTC,KRW-ETH` (기본 `KRW-BTC,KRW-ETH`)
- `SOAK_FAULT_MODE`: `ping_error` | `toxiproxy` | `none` (기본 `ping_error`)
- `SOAK_FAULT_INTERVAL`: 기본 `5m` (`ping_error` 모드의 내부 장애 주기)
- `SOAK_FAULT_DURATION`: 기본 `20s` (`SOAK_FAULT_INTERVAL`보다 작아야 함, `ping_error` 모드 전용)
- `SOAK_PING_INTERVAL_SEC`: 기본 `10`
- `SOAK_PING_TIMEOUT_SEC`: 기본 `45`
- `SOAK_LOG_EVERY`: 상태 로그 주기 (기본 `30s`)
- `SOAK_PING_TEXT`: 커스텀 텍스트 ping payload (예: `PING`)
- `SOAK_TOXIPROXY_ADDR`: toxiproxy listen 주소 (`SOAK_FAULT_MODE=toxiproxy`일 때 필수)
- `SOAK_TLS_SERVER_NAME`: TLS SNI override (기본: `SOAK_URL` 호스트)
- `SOAK_TLS_INSECURE_SKIP_VERIFY`: TLS 검증 우회 여부 (기본 `false`)

생성 파일:

- 표준 출력: JSON lines 실행 로그 (`soak_started`, `soak_status`, `ws_error`, `fault_window_start/end`(`ping_error` 모드 전용), `soak_finished`)
- `SOAK_SUMMARY_FILE`: 최종 집계 JSON (상태, 종료 사유, 설정 스냅샷, 메시지/에러 카운터, 초당 메시지 수신률)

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
go test ./pkg/common ./pkg/upbit ./pkg/bithumb ./pkg/binance -count=1

# 실행 엔트리포인트 컴파일 체크
go test ./cmd/verify_upbit ./cmd/verify_bithumb ./cmd/verify_binance -count=1

# 전체 빌드
go build -buildvcs=false ./...
```

### 실거래소 검증 러너 (verify_upbit / verify_bithumb / verify_binance)

`cmd/verify_upbit`, `cmd/verify_bithumb`, `cmd/verify_binance`는 실제 거래소 API를 호출하는 검증 러너입니다. `.env` 또는 환경변수에서 각 거래소의 `*_ACCESS_KEY`/`*_SECRET_KEY`(Binance는 `BINANCE_API_KEY`/`BINANCE_SECRET_KEY`)를 읽습니다.

⚠️ **주의**: 이 러너들은 실주문을 포함합니다. 예를 들어 `verify_upbit`는 현재가 기준 -10% 지정가 매수 주문(`NewOrder`) 후 취소하는 시나리오를 실제로 실행합니다. 실제 입금 주소 생성, 원화 입금/출금, 디지털 자산 출금처럼 되돌릴 수 없는 동작만 `skipAPI`로 제외되어 있습니다. 실행하면 실계좌에 주문이 나가므로, 키 권한과 잔고를 확인하고 신중하게 실행하세요.

```bash
go run ./cmd/verify_upbit
go run ./cmd/verify_bithumb
go run ./cmd/verify_binance
```

`verify_binance`는 다릅니다. 주문 생성/조회/취소는 `LIVE_ORDER_TEST=YES`를 설정할 때만 실행되고,
미설정 시 읽기 전용 호출(잔고·시세·주문 조회)과 `TestOrder`(실주문 없음)만 수행합니다.
출금(`Withdraw`)은 어떤 경우에도 실행하지 않습니다.

```bash
# 읽기 전용 (권장)
go run ./cmd/verify_binance

# 실주문 포함
LIVE_ORDER_TEST=YES go run ./cmd/verify_binance
```

### 인증·서명 검증 러너 (auth_check)

`auth_check`는 키를 이용해 거래소 인증/서명을 실호출로 점검하는 별도 러너입니다.

- `LIVE_ORDER_TEST` 미설정 또는 `YES`가 아님 (기본): 읽기 전용 검증만 실행 (`GetAccounts`/`GetDepositChance`). 한 거래소 키만 설정해도 동작하며, 실주문은 하지 않습니다.
- `LIVE_ORDER_TEST=YES`: 업비트/빗썸 양쪽에서 각각 6000원 한도 지정가 매수 주문 후 즉시 취소합니다. 이 모드는 양쪽 거래소의 access/secret 키 쌍이 모두 필요합니다.

안전장치: 업비트 `post_only`(즉시 체결 차단), 거래소당 주문 총액 6000원 hard cap, 거래소당 KRW 잔고 6100원 이상 요구, 수량/총액 정수(satoshi) 연산. 6000원 상한과 6100원 잔고 조건은 거래소별로 독립 적용되며, 양쪽 합산 주문 총액은 최대 12000원(수수료 별도)까지 나갈 수 있습니다. 취소는 부분 체결 이후에 이뤄질 수 있으므로, 체결/취소 실패 시 거래소당 최대 6000원어치 BTC가 매수될 수 있으니 LIVE 모드는 신중하게 실행하세요.

```bash
go run ./auth_check                        # 읽기 전용
LIVE_ORDER_TEST=YES go run ./auth_check    # 실주문 포함 (양쪽 키 필수)
```

## 추가 문서

`docs/` 디렉터리는 gitignore 처리되어 저장소에 포함되지 않는 로컬 참고 자료입니다(거래소 API 문서 정리). 저장소를 클론할 경우 이 디렉터리는 존재하지 않습니다.
