package common

import (
	"reflect"
	"testing"

	"github.com/goccy/go-json"
)

// # 회귀: 런타임에 만든 타입을 디코드할 때 라이브러리가 패닉하던 문제
//
// goccy/go-json v0.10.6 은 디코더 캐시를
// (typeptr - BaseTypeAddr) >> AddrShift 로 인덱싱합니다. 이 계산은
// typelinks 가 훑은 주소 범위 밖의 타입(런타임에 reflect 로 만든 타입)에
// 대해 uintptr 언더플로를 일으켜 거대한 인덱스로 패닉합니다.
// Go 1.26 에서 재현됐고, v0.12.0 은 맵 기반 캐시로 바뀌어 문제가 없습니다.
//
// 프로덕션 코드는 정적 타입만 쓰지만, 테스트가 reflect.SliceOf 로 만든
// 타입을 디코드하다 이 패닉을 맞았습니다. 라이브러리를 되돌리면 여기서
// 즉시 드러납니다.
func TestUnmarshal_RuntimeCreatedTypeDoesNotPanic(t *testing.T) {
	type probe struct {
		Market string `json:"market"`
		Price  string `json:"price"`
	}

	typ := reflect.SliceOf(reflect.TypeOf(probe{}))
	target := reflect.New(typ).Interface()
	doc := []byte(`[{"market":"KRW-BTC","price":"100"}]`)

	if err := json.Unmarshal(doc, target); err != nil {
		t.Fatalf("런타임 타입 디코드 실패: %v", err)
	}
	got := target.(*[]probe)
	if len(*got) != 1 || (*got)[0].Market != "KRW-BTC" {
		t.Fatalf("디코드 결과가 틀렸습니다: %+v", *got)
	}
}
