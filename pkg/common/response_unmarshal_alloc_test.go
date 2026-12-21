package common

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/goccy/go-json"
)

// TestResponseDecodeSmallBodyAllocationBudget 는 응답 디코드 경로의 할당이
// 최소 구현 대비 일정 범위 안에 있는지 확인합니다.
//
// 예산을 절대 상수로 박지 않는 이유: JSON 라이브러리 버전이 올라가면
// 절대 할당 수가 통째로 움직여, 우리 경로가 나빠졌는지 라이브러리가
// 바뀌었는지 구분할 수 없습니다. 실제로 goccy/go-json v0.10.6 -> v0.12.0
// 에서 절대값이 2배가 됐지만, 최소 구현과의 차이는 6 으로 그대로였습니다.
//
// 기준선은 본문 읽기 + Unmarshal 입니다. 우리 경로가 하는 일과 같은
// 최소 구현이라, 차이는 우리 코드가 얹는 몫(풀링 버퍼·에러 처리·헤더)만
// 남습니다. 디코드만 재면 본문 읽기 비용이 빠져 비교가 성립하지 않습니다.
func TestResponseDecodeSmallBodyAllocationBudget(t *testing.T) {
	payload := perfResponsePayload(11)
	client := perfResponseClient(payload, int64(len(payload)), false, false)
	req, err := http.NewRequest(http.MethodGet, "https://api.test/orders", nil)
	if err != nil {
		t.Fatal(err)
	}

	allocs := testing.AllocsPerRun(100, func() {
		var out []perfResponseResult
		if err := client.send(req, &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != 11 || out[10].Symbol != "BTC-USDT" {
			t.Fatalf("incomplete response: %+v", out)
		}
		perfResponseSink = out
	})

	// 기준선: 같은 본문을 새 버퍼로 읽고 Unmarshal 로 디코드합니다.
	body := []byte(payload)
	minimal := testing.AllocsPerRun(100, func() {
		buf := bytes.NewBuffer(make([]byte, 0, len(body)))
		if _, err := io.Copy(buf, bytes.NewReader(body)); err != nil {
			t.Fatal(err)
		}
		var out []perfResponseResult
		if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		perfResponseSink = out
	})

	// 측정된 차이는 두 라이브러리 버전 모두 6 이었습니다. 여유를 두어
	// 8 을 넘으면 우리 경로에 할당이 늘어난 것으로 봅니다.
	const margin = 8
	if allocs > minimal+margin {
		t.Fatalf("응답 경로 할당이 최소 구현보다 %.0f개 많습니다 (경로 %.0f, 최소 %.0f, 허용 %d)",
			allocs-minimal, allocs, minimal, margin)
	}
	t.Logf("small response allocations = %.0f (minimal %.0f, margin %d)", allocs, minimal, margin)
}
