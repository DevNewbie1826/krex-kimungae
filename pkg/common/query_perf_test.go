package common

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

var perfQuerySink string

type perfQueryCase struct {
	name   string
	keys   []string
	params map[string]any
}

func perfQueryCases() []perfQueryCase {
	cases := []perfQueryCase{
		{"empty", nil, nil},
		{"simple", []string{"market"}, map[string]any{"market": "KRW-BTC"}},
		{"mixed", []string{"a", "arr[]", "b", "flags", "mix[]", "nums", "nums64", "price", "s", "u64", "u8"}, map[string]any{
			"a": 1, "arr[]": []string{"x y", "a+b", "z"}, "b": true,
			"flags": []bool{true, false, true},
			"mix[]": []any{"x y", 1, true, float64(1e6), int64(2), uint16(7)},
			"nums":  []int{1, 2, 3, 4}, "nums64": []int64{1, 2, 3, 4},
			"price": 123456.789, "s": "hello world", "u64": uint64(42), "u8": uint8(7),
		}},
	}
	for _, key := range []struct{ name, text string }{{"plain", "orders"}, {"bracketed", "orders[]"}, {"special", "order []+&%=\xff"}} {
		for _, n := range []int{0, 1, 10, 100} {
			values := make([]string, n)
			for i := range values {
				values[i] = "value"
			}
			cases = append(cases, perfQueryCase{fmt.Sprintf("%s_%d", key.name, n), []string{key.text}, map[string]any{key.text: values}})
		}
	}
	return cases
}

func BenchmarkPerfQuery(b *testing.B) {
	for _, tc := range perfQueryCases() {
		for _, mode := range []struct {
			name   string
			encode bool
		}{{"encoded", true}, {"raw", false}} {
			b.Run(tc.name+"/"+mode.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					perfQuerySink = buildQueryParams(tc.keys, tc.params, mode.encode)
				}
			})
		}
	}
}

func TestPerfQuery_Allocations(t *testing.T) {
	for _, tc := range perfQueryCases() {
		t.Run(tc.name, func(t *testing.T) {
			old := testing.AllocsPerRun(100, func() { perfQuerySink = perfQueryFrozenBuild(tc.keys, tc.params, true) })
			got := testing.AllocsPerRun(100, func() { perfQuerySink = BuildQueryParams(tc.keys, tc.params) })
			strict := tc.name == "mixed" || tc.name == "bracketed_10" || tc.name == "bracketed_100" || tc.name == "special_10" || tc.name == "special_100"
			t.Logf("encoded allocations: frozen=%.0f candidate=%.0f", old, got)
			if got > old || (strict && got >= old) {
				t.Errorf("allocations: got %.0f, frozen %.0f; strictly fewer required=%v", got, old, strict)
			}
			oldRaw := testing.AllocsPerRun(100, func() { perfQuerySink = perfQueryFrozenBuild(tc.keys, tc.params, false) })
			raw := testing.AllocsPerRun(100, func() { perfQuerySink = BuildQueryParamsRaw(tc.keys, tc.params) })
			if raw > oldRaw {
				t.Errorf("raw allocations regressed: got %.0f, frozen %.0f", raw, oldRaw)
			}
		})
	}
}

func TestPerfQuery_ArbitraryBytesMatchFrozen(t *testing.T) {
	rng := rand.New(rand.NewSource(20260907))
	inputs := []string{"", "plain", "bracket[]", " +&%=/?#", "한 글", "\x00\xff\xc0\x80\xed\xa0\x80"}
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
		inputs = append(inputs, string([]byte{byte(i)}))
	}
	inputs = append(inputs, string(all), strings.Repeat(" []+\xff", 100))
	for i := 0; i < 256; i++ {
		bytes := make([]byte, rng.Intn(257))
		if _, err := rng.Read(bytes); err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, string(bytes))
	}
	for i, key := range inputs {
		value := inputs[(i*37+13)%len(inputs)]
		for _, n := range []int{0, 1, 10, 100} {
			values := make([]string, n)
			for j := range values {
				values[j] = value
			}
			params := map[string]any{key: values, "omitted": []any{nil}, "tail": "x y+[]", "unlisted": "no"}
			keys := []string{"absent", "omitted", key, "tail", key}
			for _, encode := range []bool{true, false} {
				got, want := buildQueryParams(keys, params, encode), perfQueryFrozenBuild(keys, params, encode)
				if got != want {
					t.Fatalf("input=%d repeats=%d encode=%v key=%q value=%q: got=%q want=%q", i, n, encode, key, value, got, want)
				}
			}
		}
	}
}

func TestPerfQuery_NumericFormatsMatchFrozen(t *testing.T) {
	values := []any{int(-1), int8(-8), int16(-16), int32(-32), int64(math.MinInt64), uint(1), uint8(8), uint16(16), uint32(32), uint64(math.MaxUint64), uintptr(64), float32(1.2), math.Copysign(0, -1), math.SmallestNonzeroFloat64, math.MaxFloat64, math.Inf(1), math.Inf(-1), math.NaN(), true, false, [2]int{1, 2}, (*int)(nil), nil}
	for _, value := range []any{values, []int{0, -1, 1000}, []int64{math.MinInt64, math.MaxInt64}, []float64{math.Inf(1), math.NaN(), math.Copysign(0, -1)}, []bool{true, false}, []string(nil), []int(nil), []int64(nil), []float64(nil), []bool(nil), []any{nil}} {
		keys, params := []string{"n[]", "n[]"}, map[string]any{"n[]": value}
		for _, encode := range []bool{false, true} {
			if got, want := buildQueryParams(keys, params, encode), perfQueryFrozenBuild(keys, params, encode); got != want {
				t.Fatalf("value=%#v encode=%v got=%q want=%q", value, encode, got, want)
			}
		}
	}
}

type perfQueryStringer struct {
	calls  *int
	params map[string]any
}

func (s perfQueryStringer) String() string {
	*s.calls++
	s.params["later"] = strconv.Itoa(*s.calls)
	return "call +" + strconv.Itoa(*s.calls)
}

func TestPerfQuery_StringerFrequencyAndOrder(t *testing.T) {
	for _, encode := range []bool{false, true} {
		for _, build := range []func([]string, map[string]any, bool) string{perfQueryFrozenBuild, buildQueryParams} {
			calls := 0
			params := map[string]any{"later": "initial"}
			s := perfQueryStringer{&calls, params}
			params["k []"] = []any{nil, s, s, nil}
			params["scalar"] = s
			got := build([]string{"k []", "later", "k []", "scalar", "later"}, params, encode)
			want := "k []=call +1&k []=call +2&later=2&k []=call +3&k []=call +4&scalar=call +5&later=5"
			if encode {
				want = "k%20[]=call%20%2B1&k%20[]=call%20%2B2&later=2&k%20[]=call%20%2B3&k%20[]=call%20%2B4&scalar=call%20%2B5&later=5"
			}
			if calls != 5 || got != want {
				t.Fatalf("calls=%d got=%q want=%q", calls, got, want)
			}
		}
	}
}

func TestPerfQuery_HTTPQuerySurface(t *testing.T) {
	const want = "a%20[]=x%20y&a%20[]=a%2Bb&a%20[]=%FF&z=true"
	observed := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed <- r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := NewClient(server.URL, "", "", "", func(_ *BaseClient, keys []string, params map[string]any, req *http.Request) error {
		if req.URL.RawQuery != want {
			return fmt.Errorf("signer encoded query: got %q want %q", req.URL.RawQuery, want)
		}
		const raw = "a []=x y&a []=a+b&a []=\xff&z=true"
		if got := BuildQueryParamsRaw(keys, params); got != raw {
			return fmt.Errorf("signer raw query: got %q want %q", got, raw)
		}
		return nil
	}, nil)
	client.HttpClient = server.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.DoQuery(ctx, http.MethodGet, true, "/query", map[string]any{
		"a []": []string{"x y", "a+b", "\xff"}, "z": true, "nil": nil,
	}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-observed:
		if got != want {
			t.Fatalf("HTTP query: got %q want %q", got, want)
		}
	default:
		t.Fatal("HTTP request was not observed")
	}
}

// Frozen verbatim from query_params.go at 4639780690090d62217e45ef4989ca9d2fa039a3,
// with private symbol renames only. Do not share candidate helpers: this oracle
// preserves the old allocation behavior as well as byte escaping and conversion.
func perfQueryFrozenBuild(keys []string, params map[string]any, encode bool) string {
	if len(keys) == 0 {
		return ""
	}

	var b strings.Builder

	for _, k := range keys {
		val := params[k]
		if val == nil {
			continue
		}

		switch v := val.(type) {
		case []string:
			for _, s := range v {
				perfQueryFrozenAppend(&b, k, s, encode)
			}
		case []int:
			for _, n := range v {
				perfQueryFrozenAppend(&b, k, strconv.Itoa(n), encode)
			}
		case []int64:
			for _, n := range v {
				perfQueryFrozenAppend(&b, k, strconv.FormatInt(n, 10), encode)
			}
		case []float64:
			for _, f := range v {
				// 'f', -1 은 가장 정밀하면서도 불필요한 0을 제거한 포맷입니다.
				perfQueryFrozenAppend(&b, k, strconv.FormatFloat(f, 'f', -1, 64), encode)
			}
		case []bool:
			for _, boolVal := range v {
				perfQueryFrozenAppend(&b, k, strconv.FormatBool(boolVal), encode)
			}
		case []any:
			// 만약 데이터 소스가 map[string]any라 슬라이스 내부도 any일 경우를 대비
			for _, item := range v {
				if item == nil {
					continue
				}
				perfQueryFrozenAppend(&b, k, perfQueryFrozenValue(item), encode)
			}

		default:
			perfQueryFrozenAppend(&b, k, perfQueryFrozenValue(v), encode)
		}
	}

	return b.String()
}

func perfQueryFrozenValue(v any) string {
	switch tv := v.(type) {
	case string:
		return tv
	case int:
		return strconv.Itoa(tv)
	case int8:
		return strconv.FormatInt(int64(tv), 10)
	case int16:
		return strconv.FormatInt(int64(tv), 10)
	case int32:
		return strconv.FormatInt(int64(tv), 10)
	case int64:
		return strconv.FormatInt(tv, 10)
	case uint:
		return strconv.FormatUint(uint64(tv), 10)
	case uint8:
		return strconv.FormatUint(uint64(tv), 10)
	case uint16:
		return strconv.FormatUint(uint64(tv), 10)
	case uint32:
		return strconv.FormatUint(uint64(tv), 10)
	case uint64:
		return strconv.FormatUint(tv, 10)
	case uintptr:
		return strconv.FormatUint(uint64(tv), 10)
	case float64:
		return strconv.FormatFloat(tv, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(tv), 'f', -1, 32)
	case bool:
		return strconv.FormatBool(tv)
	default:
		return fmt.Sprint(tv)
	}
}

func perfQueryFrozenAppend(b *strings.Builder, key, value string, encode bool) {
	if b.Len() > 0 {
		b.WriteByte('&')
	}
	if encode {
		b.WriteString(perfQueryFrozenEscapeKey(key))
		b.WriteByte('=')
		b.WriteString(perfQueryFrozenEscapeValue(value))
		return
	}
	b.WriteString(key)
	b.WriteByte('=')
	b.WriteString(value)
}

func perfQueryFrozenEscapeValue(value string) string {
	escaped := url.QueryEscape(value)
	return strings.ReplaceAll(escaped, "+", "%20")
}

func perfQueryFrozenEscapeKey(key string) string {
	escaped := perfQueryFrozenEscapeValue(key)
	escaped = strings.ReplaceAll(escaped, "%5B", "[")
	escaped = strings.ReplaceAll(escaped, "%5D", "]")
	return escaped
}
