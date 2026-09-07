package common

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

var perfJSONSink string

func TestPerfJSON_ExactBytesAndSpanBoundaries(t *testing.T) {
	controls := []string{
		`\u0000`, `\u0001`, `\u0002`, `\u0003`, `\u0004`, `\u0005`, `\u0006`, `\u0007`,
		`\u0008`, `\t`, `\n`, `\u000b`, `\u000c`, `\r`, `\u000e`, `\u000f`,
		`\u0010`, `\u0011`, `\u0012`, `\u0013`, `\u0014`, `\u0015`, `\u0016`, `\u0017`,
		`\u0018`, `\u0019`, `\u001a`, `\u001b`, `\u001c`, `\u001d`, `\u001e`, `\u001f`,
	}
	for c := 0; c < 256; c++ {
		raw := string([]byte{byte(c)})
		want := raw
		if c < len(controls) {
			want = controls[c]
		} else if c == '"' {
			want = `\"`
		} else if c == '\\' {
			want = `\\`
		}
		t.Run(fmt.Sprintf("byte_%02x", c), func(t *testing.T) {
			for _, edges := range [][2]string{{"", ""}, {"ordinary", ""}, {"", "tail"}, {"ordinary", "tail"}} {
				input := edges[0] + raw + raw + edges[1]
				escaped := edges[0] + want + want + edges[1]
				var b strings.Builder
				b.WriteString("prefix:")
				writeEscapedJSONString(&b, input)
				if got := b.String(); got != "prefix:"+escaped {
					t.Fatalf("content: got=%q want=%q", got, "prefix:"+escaped)
				}
				body, err := BuildBodyParams([]string{input}, map[string]any{input: []string{input}})
				if expected := `{"` + escaped + `":["` + escaped + `"]}`; err != nil || body != expected {
					t.Fatalf("body: got=%q err=%v want=%q", body, err, expected)
				}
			}
		})
	}
	for _, input := range []string{"", "ordinary", "<>&\u2028\u2029", "한글😀", "\xc0\xaf\xed\xa0\x80\xf4\x90\x80\x80", strings.Repeat("abc", 4096)} {
		var b strings.Builder
		writeEscapedString(&b, input)
		if got, want := b.String(), `"`+input+`"`; got != want {
			t.Fatalf("raw bytes: got=%q want=%q", got, want)
		}
	}
}

type perfJSONMarshaler struct {
	calls *[]string
	name  string
	err   error
}

func (m *perfJSONMarshaler) MarshalJSON() ([]byte, error) {
	*m.calls = append(*m.calls, m.name)
	if m.err != nil {
		return nil, m.err
	}
	return []byte(`{"html":"<>&","n":1e+09}`), nil
}

func TestPerfJSON_CustomMarshalerCallsAndFallback(t *testing.T) {
	t.Run("duplicates_nested_and_omitted", func(t *testing.T) {
		var calls []string
		m := &perfJSONMarshaler{calls: &calls, name: "used"}
		unused := &perfJSONMarshaler{calls: &calls, name: "unused"}
		body, err := BuildBodyParams([]string{"missing", "nil", "m", "nested", "m"}, map[string]any{
			"m": m, "nested": []any{m, nil}, "nil": nil, "unused": unused,
		})
		const encoded = `{"html":"\u003c\u003e\u0026","n":1e+09}`
		want := `{"m":` + encoded + `,"nested":[` + encoded + `,null],"m":` + encoded + `}`
		if err != nil || body != want {
			t.Fatalf("body: got=%q err=%v want=%q", body, err, want)
		}
		if got := strings.Join(calls, ","); got != "used,used,used" {
			t.Fatalf("marshaler calls: %q", got)
		}
	})
	t.Run("error_stops_without_extra_calls", func(t *testing.T) {
		var calls []string
		sentinel := errors.New("marshal sentinel")
		params := map[string]any{
			"a": &perfJSONMarshaler{calls: &calls, name: "a"},
			"b": []any{"prefix", &perfJSONMarshaler{calls: &calls, name: "b", err: sentinel}},
			"c": &perfJSONMarshaler{calls: &calls, name: "c"},
		}
		body, err := BuildBodyParams([]string{"a", "b", "c"}, params)
		if body != "" || !errors.Is(err, sentinel) {
			t.Fatalf("body=%q err=%v", body, err)
		}
		if got := strings.Join(calls, ","); got != "a,b" {
			t.Fatalf("marshaler calls: %q", got)
		}
	})
	t.Run("named_slice_uses_goccy", func(t *testing.T) {
		type namedStrings []string
		for _, tc := range []struct {
			value any
			want  string
		}{
			{[]string(nil), `[]`},
			{namedStrings(nil), `null`},
			{[]byte(nil), `null`},
			{namedStrings{"<>&\u2028"}, `["\u003c\u003e\u0026\u2028"]`},
		} {
			body, err := BuildBodyParams([]string{"v"}, map[string]any{"v": tc.value})
			if want := `{"v":` + tc.want + `}`; err != nil || body != want {
				t.Fatalf("value=%#v body=%q err=%v want=%q", tc.value, body, err, want)
			}
		}
	})
}

func perfJSONInputs() []struct{ name, value string } {
	return []struct{ name, value string }{
		{"empty", ""},
		{"short_ordinary", "KRW-BTC-order-123"},
		{"long_ordinary", strings.Repeat("ordinary-1234567", 512)},
		{"sparse_escapes", strings.Repeat(strings.Repeat("a", 255)+"\n", 32)},
		{"dense_escapes", strings.Repeat("\"\\\n\r\t\x00\b\f\x1f", 512)},
		{"mixed_escapes", "hello\nworld\t\"quote\"\\slash\x00\x01\x1f"},
	}
}

func TestPerfJSON_LongOrdinaryAllocationBudget(t *testing.T) {
	input := strings.Repeat("ordinary", 1024)
	allocs := testing.AllocsPerRun(100, func() {
		var b strings.Builder
		writeEscapedString(&b, input)
		perfJSONSink = b.String()
	})
	if perfJSONSink != `"`+input+`"` {
		t.Fatal("long ordinary output changed")
	}
	// One allocation for the opening quote and one for the ordinary span;
	// allow one additional growth without permitting byte-at-a-time growth.
	if allocs > 3 {
		t.Fatalf("long ordinary string allocations = %.0f, want <= 3", allocs)
	}
}

func BenchmarkPerfJSONEscapedString(b *testing.B) {
	for _, input := range perfJSONInputs() {
		b.Run(input.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(input.value)))
			for i := 0; i < b.N; i++ {
				var sb strings.Builder
				writeEscapedString(&sb, input.value)
				perfJSONSink = sb.String()
			}
		})
	}
}

func BenchmarkPerfJSONBody(b *testing.B) {
	for _, input := range perfJSONInputs() {
		b.Run(input.name, func(b *testing.B) {
			params := map[string]any{"market": "KRW-BTC", "memo": input.value, "tags": []string{"buy", input.value}, "price": 123456.789, "active": true}
			keys := []string{"active", "market", "memo", "price", "tags"}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				body, err := BuildBodyParams(keys, params)
				if err != nil {
					b.Fatal(err)
				}
				perfJSONSink = body
			}
		})
	}
}
