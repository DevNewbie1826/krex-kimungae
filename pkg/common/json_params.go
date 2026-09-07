package common

import (
	"strconv"
	"strings"

	"github.com/goccy/go-json"
)

// StructToMap converts any struct to map[string]any using JSON marshal/unmarshal
func StructToMap[T any](v T) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}

	return result, nil
}

func BuildBodyParams(keys []string, params map[string]any) (string, error) {
	if len(keys) == 0 {
		return "", nil
	}

	var b strings.Builder

	b.WriteByte('{')
	first := true

	for _, k := range keys {
		val := params[k]
		if val == nil {
			continue
		}

		if !first {
			b.WriteByte(',')
		}

		// 1. Key 작성 (이스케이프 처리 포함)
		b.WriteByte('"')
		writeEscapedJSONString(&b, k)
		b.WriteString("\":")

		if err := writeJSONValue(&b, val); err != nil {
			return "", err
		}

		first = false
	}

	b.WriteByte('}')
	return b.String(), nil
}

func writeJSONValue(b *strings.Builder, val any) error {
	switch v := val.(type) {
	case string:
		writeEscapedString(b, v) // 이스케이프 로직 적용
		return nil
	case int:
		b.WriteString(strconv.Itoa(v))
		return nil
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
		return nil
	case float64:
		b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
		return nil
	case bool:
		b.WriteString(strconv.FormatBool(v))
		return nil

	case []string:
		b.WriteByte('[')
		for i, s := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeEscapedString(b, s) // 슬라이스 내부 문자열도 이스케이프
		}
		b.WriteByte(']')
		return nil

	case []int:
		b.WriteByte('[')
		for i, n := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(n))
		}
		b.WriteByte(']')
		return nil

	case []int64:
		b.WriteByte('[')
		for i, n := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.FormatInt(n, 10))
		}
		b.WriteByte(']')
		return nil

	case []float64:
		b.WriteByte('[')
		for i, f := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
		}
		b.WriteByte(']')
		return nil

	case []bool:
		b.WriteByte('[')
		for i, bv := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.FormatBool(bv))
		}
		b.WriteByte(']')
		return nil

	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSONValue(b, item); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil

	default:
		// 복잡한 구조체나 맵은 표준 라이브러리로 안전하게 처리 (Fallback)
		res, err := json.Marshal(v)
		if err != nil {
			return err
		}
		b.Write(res)
		return nil
	}
}

const lowerHex = "0123456789abcdef"

// writeEscapedJSONString은 따옴표 없이 문자열 내용만 이스케이프 처리합니다.
func writeEscapedJSONString(b *strings.Builder, s string) {
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c != '"' && c != '\\' {
			continue
		}
		if start < i {
			b.WriteString(s[start:i])
		}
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
			b.WriteString(`\u00`)
			b.WriteByte(lowerHex[c>>4])
			b.WriteByte(lowerHex[c&0x0f])
		}
		start = i + 1
	}
	if start < len(s) {
		b.WriteString(s[start:])
	}
}

func writeEscapedString(b *strings.Builder, s string) {
	b.WriteByte('"')
	writeEscapedJSONString(b, s)
	b.WriteByte('"')
}
