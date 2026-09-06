package common

import (
	"reflect"
	"testing"
)

func TestBuildQueryParams_ValueBranches(t *testing.T) {
	for _, tc := range []struct {
		name         string
		value        any
		encoded, raw string
	}{
		{"string", "a b+&=[]", "a%20b%2B%26%3D%5B%5D", "a b+&=[]"},
		{"int", int(-7), "-7", "-7"},
		{"int8", int8(-8), "-8", "-8"},
		{"int16", int16(-16), "-16", "-16"},
		{"int32", int32(-32), "-32", "-32"},
		{"int64", int64(-9223372036854775808), "-9223372036854775808", "-9223372036854775808"},
		{"uint", uint(7), "7", "7"},
		{"uint8", uint8(8), "8", "8"},
		{"uint16", uint16(16), "16", "16"},
		{"uint32", uint32(32), "32", "32"},
		{"uint64", uint64(18446744073709551615), "18446744073709551615", "18446744073709551615"},
		{"uintptr", uintptr(64), "64", "64"},
		{"float32", float32(1.2), "1.2", "1.2"},
		{"float64", float64(1e-9), "0.000000001", "0.000000001"},
		{"bool", false, "false", "false"},
		{"strings", []string{"a b", ""}, "a%20b&k[]=", "a b&k[]="},
		{"ints", []int{-1, 2}, "-1&k[]=2", "-1&k[]=2"},
		{"int64s", []int64{-3, 4}, "-3&k[]=4", "-3&k[]=4"},
		{"floats", []float64{1e20, 1e-9}, "100000000000000000000&k[]=0.000000001", "100000000000000000000&k[]=0.000000001"},
		{"bools", []bool{true, false}, "true&k[]=false", "true&k[]=false"},
		{"mixed", []any{nil, int8(-8), float32(1.2), "a+b", nil}, "-8&k[]=1.2&k[]=a%2Bb", "-8&k[]=1.2&k[]=a+b"},
		{"fallback_array", [2]int{1, 2}, "%5B1%202%5D", "[1 2]"},
		{"typed_nil_pointer", (*int)(nil), "%3Cnil%3E", "<nil>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := map[string]any{"k[]": tc.value}
			if got := BuildQueryParams([]string{"k[]"}, params); got != "k[]="+tc.encoded {
				t.Fatalf("encoded: got=%q want=%q", got, "k[]="+tc.encoded)
			}
			if got := BuildQueryParamsRaw([]string{"k[]"}, params); got != "k[]="+tc.raw {
				t.Fatalf("raw: got=%q want=%q", got, "k[]="+tc.raw)
			}
		})
	}
}

func TestBuildQueryParams_OmissionAndCallerOrder(t *testing.T) {
	params := map[string]any{
		"nil": nil, "strings": []string(nil), "ints": []int{}, "int64s": []int64(nil),
		"floats": []float64{}, "bools": []bool(nil), "mixed": []any{nil},
		"b": "", "a &[]": "한 글", "unlisted": "excluded",
	}
	keys := []string{"missing", "nil", "strings", "ints", "int64s", "floats", "bools", "mixed", "b", "a &[]", "b"}
	if got, want := BuildQueryParams(keys, params), "b=&a%20%26[]=%ED%95%9C%20%EA%B8%80&b="; got != want {
		t.Fatalf("encoded: got=%q want=%q", got, want)
	}
	if got, want := BuildQueryParamsRaw(keys, params), "b=&a &[]=한 글&b="; got != want {
		t.Fatalf("raw: got=%q want=%q", got, want)
	}
	for _, build := range []func([]string, map[string]any) string{BuildQueryParams, BuildQueryParamsRaw} {
		if got := build(nil, params); got != "" {
			t.Fatalf("empty keys: got=%q", got)
		}
		if got := build(keys[:8], params); got != "" {
			t.Fatalf("all omitted: got=%q", got)
		}
	}
}

func TestSortKeys_PreservesAllKeysAndNonNilEmpty(t *testing.T) {
	for _, params := range []map[string]any{nil, {}} {
		if got := SortKeys(params); got == nil || len(got) != 0 {
			t.Fatalf("empty keys must be non-nil: got=%#v", got)
		}
	}
	params := map[string]any{"z": nil, "a": 1, "A": 2, "": 3}
	if got, want := SortKeys(params), []string{"", "A", "a", "z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("keys: got=%q want=%q", got, want)
	}
	if len(params) != 4 || params["a"] != 1 {
		t.Fatalf("input mutated: %#v", params)
	}
}
