package common

import (
	"strings"
	"testing"
)

func TestBuildURL_EmptyQuery_NoTrailingQuestion(t *testing.T) {
	got := BuildURL("https://api.test", "/v1/orders", "")
	if got != "https://api.test/v1/orders" {
		t.Fatalf("url mismatch: got=%s", got)
	}
}

func TestBuildQueryParams_SortsAndSkipsNil(t *testing.T) {
	params := map[string]any{
		"b": true,
		"a": 1,
		"z": nil,
	}
	keys := SortKeys(params)
	got := BuildQueryParams(keys, params)
	if got != "a=1&b=true" {
		t.Fatalf("query mismatch: got=%s", got)
	}
}

func TestBuildQueryParams_EncodingPolicy(t *testing.T) {
	params := map[string]any{
		"space": "a b",
		"plus":  "a+b",
		"arr[]": []string{"x y"},
	}
	keys := SortKeys(params)
	got := BuildQueryParams(keys, params)
	want := "arr[]=x%20y&plus=a%2Bb&space=a%20b"
	if got != want {
		t.Fatalf("query mismatch: got=%s want=%s", got, want)
	}
}

func TestBuildQueryParamsRaw_NoURLEscaping(t *testing.T) {
	params := map[string]any{
		"identifier": "order id + 100%",
		"market":     "KRW-BTC",
		"uuids[]":    []string{"u 1", "u&2"},
	}
	keys := SortKeys(params)
	got := BuildQueryParamsRaw(keys, params)
	want := "identifier=order id + 100%&market=KRW-BTC&uuids[]=u 1&uuids[]=u&2"
	if got != want {
		t.Fatalf("raw query mismatch: got=%s want=%s", got, want)
	}
}

func TestBuildBodyParams_EscapesString(t *testing.T) {
	params := map[string]any{
		"a": "x\"y\n",
		"b": true,
	}
	keys := SortKeys(params)
	got, err := BuildBodyParams(keys, params)
	if err != nil {
		t.Fatalf("BuildBodyParams error: %v", err)
	}
	if got != `{"a":"x\"y\n","b":true}` {
		t.Fatalf("body mismatch: got=%s", got)
	}
}

func TestBuildBodyParams_EscapesKey(t *testing.T) {
	params := map[string]any{
		`key"with"quote`: "value",
		`back\slash`:     "v",
		"new\nline":      "v2",
	}
	keys := SortKeys(params)
	got, err := BuildBodyParams(keys, params)
	if err != nil {
		t.Fatalf("BuildBodyParams error: %v", err)
	}
	// Key의 특수문자도 이스케이프되어야 함
	if !strings.Contains(got, `"key\"with\"quote":"value"`) {
		t.Fatalf("key quote escape mismatch: got=%s", got)
	}
	if !strings.Contains(got, `"back\\slash":"v"`) {
		t.Fatalf("key backslash escape mismatch: got=%s", got)
	}
	if !strings.Contains(got, `"new\nline":"v2"`) {
		t.Fatalf("key newline escape mismatch: got=%s", got)
	}
}

func TestBuildBodyParams_PropagatesMarshalError(t *testing.T) {
	params := map[string]any{
		"bad": func() {},
	}

	keys := SortKeys(params)
	_, err := BuildBodyParams(keys, params)
	if err == nil {
		t.Fatal("expected marshal error")
	}
	if !strings.Contains(err.Error(), "unsupported type") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestQueryAndBody_DeterministicOutput(t *testing.T) {
	buildQueryParams := func() map[string]any {
		return map[string]any{
			"z":     nil,
			"arr[]": []string{"x y", "a+b"},
			"mix[]": []any{int8(7), uint16(9), true, float64(1e6), "a b", nil},
			"a":     int64(1),
			"b":     true,
			"s":     "x y",
		}
	}

	buildBodyParams := func() map[string]any {
		return map[string]any{
			"a":   "x\"y\n\t" + string([]byte{0x01}),
			"arr": []string{"x y", "a+b"},
			"b":   true,
		}
	}

	const wantQuery = "a=1&arr[]=x%20y&arr[]=a%2Bb&b=true&mix[]=7&mix[]=9&mix[]=true&mix[]=1000000&mix[]=a%20b&s=x%20y"
	const wantBody = `{"a":"x\"y\n\t\u0001","arr":["x y","a+b"],"b":true}`

	for i := 0; i < 200; i++ {
		queryParams := buildQueryParams()
		queryKeys := SortKeys(queryParams)
		gotQuery := BuildQueryParams(queryKeys, queryParams)
		if gotQuery != wantQuery {
			t.Fatalf("query mismatch at iter=%d: got=%s want=%s", i, gotQuery, wantQuery)
		}

		bodyParams := buildBodyParams()
		bodyKeys := SortKeys(bodyParams)
		gotBody, err := BuildBodyParams(bodyKeys, bodyParams)
		if err != nil {
			t.Fatalf("BuildBodyParams error at iter=%d: %v", i, err)
		}
		if gotBody != wantBody {
			t.Fatalf("body mismatch at iter=%d: got=%s want=%s", i, gotBody, wantBody)
		}
	}
}

func TestSortKeys_FastPaths(t *testing.T) {
	if got := SortKeys(nil); len(got) != 0 {
		t.Fatalf("expected empty keys for nil map, got=%v", got)
	}

	one := map[string]any{"only": 1}
	got := SortKeys(one)
	if len(got) != 1 || got[0] != "only" {
		t.Fatalf("single-key fast path mismatch: got=%v", got)
	}
}

func TestStructToMap_Basic(t *testing.T) {
	type req struct {
		IsDetails bool `json:"is_details"`
		Count     int  `json:"count"`
	}

	got, err := StructToMap(req{IsDetails: true, Count: 3})
	if err != nil {
		t.Fatalf("StructToMap error: %v", err)
	}
	if got["is_details"] != true {
		t.Fatalf("is_details mismatch: got=%v", got["is_details"])
	}
	if got["count"] != float64(3) {
		t.Fatalf("count mismatch: got=%v", got["count"])
	}
}
