package common

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

var benchmarkSink string

func BenchmarkStructToMap(b *testing.B) {
	type req struct {
		IsDetails bool   `json:"is_details"`
		Market    string `json:"market"`
		Count     int    `json:"count"`
	}
	input := req{IsDetails: true, Market: "KRW-BTC", Count: 10}

	b.Run("struct", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			m, err := StructToMap(input)
			if err != nil {
				b.Fatalf("StructToMap failed: %v", err)
			}
			benchmarkSink = m["market"].(string)
		}
	})
}

func BenchmarkBuildQueryParams(b *testing.B) {
	params := map[string]any{
		"a":      1,
		"arr[]":  []string{"x y", "a+b", "z"},
		"b":      true,
		"flags":  []bool{true, false, true},
		"mix[]":  []any{"x y", 1, true, float64(1e6), int64(2), uint16(7)},
		"nums":   []int{1, 2, 3, 4},
		"nums64": []int64{1, 2, 3, 4},
		"price":  123456.789,
		"s":      "hello world",
		"u64":    uint64(42),
		"u8":     uint8(7),
	}
	keys := SortKeys(params)

	b.Run("optimized", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			benchmarkSink = BuildQueryParams(keys, params)
		}
	})

	b.Run("legacy", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			benchmarkSink = legacyBuildQueryParams(keys, params)
		}
	})
}

func BenchmarkWriteEscapedString(b *testing.B) {
	input := "hello\nworld\t\"quote\"\\slash" + string([]byte{0x00, 0x01, 0x1f})

	b.Run("optimized", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var sb strings.Builder
			writeEscapedString(&sb, input)
			benchmarkSink = sb.String()
		}
	})

	b.Run("legacy", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var sb strings.Builder
			legacyWriteEscapedString(&sb, input)
			benchmarkSink = sb.String()
		}
	})
}

func BenchmarkBuildBodyParams(b *testing.B) {
	params := map[string]any{
		"a":   "x y",
		"arr": []string{"x y", "a+b"},
		"b":   true,
		"n":   int64(123),
	}
	keys := SortKeys(params)

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s, err := BuildBodyParams(keys, params)
		if err != nil {
			b.Fatalf("BuildBodyParams failed: %v", err)
		}
		benchmarkSink = s
	}
}

func legacyBuildQueryParams(keys []string, params map[string]any) string {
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
				appendKeyValue(&b, k, s)
			}
		case []int:
			for _, n := range v {
				appendKeyValue(&b, k, strconv.Itoa(n))
			}
		case []int64:
			for _, n := range v {
				appendKeyValue(&b, k, strconv.FormatInt(n, 10))
			}
		case []float64:
			for _, f := range v {
				appendKeyValue(&b, k, strconv.FormatFloat(f, 'f', -1, 64))
			}
		case []bool:
			for _, boolVal := range v {
				appendKeyValue(&b, k, strconv.FormatBool(boolVal))
			}
		case []any:
			for _, item := range v {
				if item == nil {
					continue
				}
				appendKeyValue(&b, k, fmt.Sprint(item))
			}
		default:
			var strVal string
			switch tv := v.(type) {
			case string:
				strVal = tv
			case int:
				strVal = strconv.Itoa(tv)
			case int64:
				strVal = strconv.FormatInt(tv, 10)
			case float64:
				strVal = strconv.FormatFloat(tv, 'f', -1, 64)
			case bool:
				strVal = strconv.FormatBool(tv)
			default:
				strVal = fmt.Sprint(tv)
			}
			appendKeyValue(&b, k, strVal)
		}
	}

	return b.String()
}

func legacyWriteEscapedString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(b, `\u%04x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

func appendKeyValue(b *strings.Builder, key, value string) {
	appendQueryValue(b, key, value, true)
}
