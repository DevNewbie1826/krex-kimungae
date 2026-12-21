package common

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/goccy/go-json"
)

func TestBuildBodyParams_ValueBranches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{"string_bytes", "\"\\\n\r\t\b\f\x00\x1f<>&\u2028\xff", `"\"\\\n\r\t\u0008\u000c\u0000\u001f<>&` + "\u2028\xff" + `"`},
		{"int", int(-7), "-7"},
		{"int64", int64(-9223372036854775808), "-9223372036854775808"},
		{"float64", float64(1e20), "100000000000000000000"},
		{"small_float", float64(1e-9), "0.000000001"},
		{"negative_zero", math.Copysign(0, -1), "-0"},
		{"nan", math.NaN(), "NaN"},
		{"positive_infinity", math.Inf(1), "+Inf"},
		{"negative_infinity", math.Inf(-1), "-Inf"},
		{"bool", false, "false"},
		{"strings", []string{"a\n", "b\""}, `["a\n","b\""]`},
		{"ints", []int{-1, 2}, "[-1,2]"},
		{"int64s", []int64{-3, 4}, "[-3,4]"},
		{"floats", []float64{1e20, 1e-9}, "[100000000000000000000,0.000000001]"},
		{"bools", []bool{true, false}, "[true,false]"},
		{"mixed", []any{nil, []any{int8(7), "a\t"}, true}, `[null,[7,"a\t"],true]`},
		{"nil_strings", []string(nil), "[]"},
		{"nil_ints", []int(nil), "[]"},
		{"nil_int64s", []int64(nil), "[]"},
		{"nil_floats", []float64(nil), "[]"},
		{"nil_bools", []bool(nil), "[]"},
		{"nil_mixed", []any(nil), "[]"},
		{"fallback_uint64", uint64(18446744073709551615), "18446744073709551615"},
		{"fallback_float32", float32(1.2), "1.2"},
		{"fallback_bytes", []byte{1, 2}, `"AQI="`},
		{"fallback_map", map[string]any{"html": "<>&"}, `{"html":"\u003c\u003e\u0026"}`},
		{"fallback_nil_map", map[string]any(nil), "null"},
		{"fallback_nil_pointer", (*int)(nil), "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildBodyParams([]string{"k"}, map[string]any{"k": tc.value})
			if err != nil {
				t.Fatal(err)
			}
			if want := `{"k":` + tc.want + `}`; got != want {
				t.Fatalf("body: got=%q want=%q", got, want)
			}
		})
	}
}

func TestBuildBodyParams_OmissionAndCallerOrder(t *testing.T) {
	params := map[string]any{"nil": nil, "a": 1, "b": 2, "unlisted": true}
	for _, tc := range []struct {
		keys []string
		want string
	}{
		{nil, ""},
		{[]string{}, ""},
		{[]string{"missing", "nil"}, "{}"},
		{[]string{"missing", "b", "nil", "a", "b"}, `{"b":2,"a":1,"b":2}`},
	} {
		got, err := BuildBodyParams(tc.keys, params)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("keys=%q: got=%q want=%q", tc.keys, got, tc.want)
		}
	}
}

func TestBuildBodyParams_NestedErrorDiscardsPartialBody(t *testing.T) {
	params := map[string]any{"good": 1, "bad": []any{"prefix", []any{func() {}}}}
	got, err := BuildBodyParams([]string{"good", "bad"}, params)
	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) || err.Error() != "json: unsupported type: func()" {
		t.Fatalf("error: got=%v (%T)", err, err)
	}
	if got != "" {
		t.Fatalf("partial body leaked: %q", got)
	}
}

func TestStructToMap_JSONSemantics(t *testing.T) {
	type request struct {
		Count   int    `json:"count,string"`
		Empty   string `json:"empty,omitempty"`
		Ignored string `json:"-"`
		Nested  []int  `json:"nested"`
	}
	got, err := StructToMap(request{Count: 7, Ignored: "secret", Nested: []int{2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"count": "7", "nested": []any{float64(2), float64(3)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("map: got=%#v want=%#v", got, want)
	}
}

func TestStructToMap_NullAndErrors(t *testing.T) {
	got, err := StructToMap((*int)(nil))
	if err != nil || got != nil {
		t.Fatalf("null: got=%#v err=%v", got, err)
	}
	t.Run("marshal", func(t *testing.T) {
		got, err := StructToMap(func() {})
		var unsupported *json.UnsupportedTypeError
		if got != nil || !errors.As(err, &unsupported) || err.Error() != "json: unsupported type: func()" {
			t.Fatalf("marshal: got=%#v err=%v (%T)", got, err, err)
		}
	})
	t.Run("unmarshal", func(t *testing.T) {
		got, err := StructToMap(1)
		// 에러의 구체 타입과 문구는 JSON 라이브러리가 정합니다. 여기서
		// 고정하면 의존성을 올릴 때마다 깨지는데, StructToMap 의 계약은
		// "map 이 아니면 nil 과 에러를 돌려준다" 입니다.
		if got != nil || err == nil {
			t.Fatalf("unmarshal: got=%#v err=%v", got, err)
		}
	})
}
