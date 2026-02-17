# krex

`krex`는 Upbit/Bithumb용 Go REST API 클라이언트입니다.

## 주요 기능

- `pkg/common`의 `BaseClient`로 요청/응답/인증 공통화
- 거래소별 서명기(`Signer`)와 에러 디코더(`ErrorDecoder`) 분리
- `DoQuery`/`DoBody` 기반의 일관된 요청 인터페이스
- query/body 직렬화 일관성 유지(서명 입력과 전송 파라미터 정합)

## 디렉터리 구조

```text
.
├── cmd/                    # 실거래소 검증 실행 코드
│   ├── verify_upbit/
│   └── verify_bithumb/
├── pkg/
│   ├── common/             # REST 공통 클라이언트/직렬화/gzipclient
│   ├── upbit/              # Upbit REST API
│   └── bithumb/            # Bithumb REST API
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

	"github.com/devNewbie1826/krex/pkg/upbit"
)

func main() {
	client := upbit.NewClient("YOUR_ACCESS_KEY", "YOUR_SECRET_KEY")

	accounts, err := client.GetAccounts(context.Background())
	if err != nil {
		panic(err)
	}

	fmt.Println("accounts:", len(accounts))
}
```

## 공통 클라이언트 설계

- `DoQuery(ctx, method, auth, path, params, result)`
  - query 파라미터 요청
- `DoBody(ctx, method, auth, path, params, result)`
  - JSON body 요청
- `Signer`
  - `func(bc *BaseClient, keys []string, params map[string]any, req *http.Request) error`
- `ErrorDecoder`
  - `func(r io.Reader, statusCode int) (matched bool, err error)`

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
