package common

import (
	"fmt"
	"net/url"
	"sort"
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

func BuildURL(api, path, query string) string {
	var b strings.Builder

	b.WriteString(api)
	b.WriteString(path)

	if query != "" {
		b.WriteByte('?')
		b.WriteString(query)
	}

	return b.String()
}

func SortKeys(params map[string]any) []string {
	switch len(params) {
	case 0:
		return []string{}
	case 1:
		for k := range params {
			return []string{k}
		}
	}

	keys := make([]string, len(params))

	i := 0
	for k := range params {
		keys[i] = k
		i++
	}

	sort.Strings(keys)
	return keys
}

func BuildQueryParams(keys []string, params map[string]any) string {
	return buildQueryParams(keys, params, true)
}

// BuildQueryParamsRaw는 BuildQueryParams와 동일한 정렬/구분자를 사용하되
// 키와 값을 URL 인코딩하지 않은 원본 쿼리 문자열을 반환합니다.
// Upbit query_hash 서명처럼 인코딩 전 쿼리 문자열이 필요한 경우 사용합니다.
func BuildQueryParamsRaw(keys []string, params map[string]any) string {
	return buildQueryParams(keys, params, false)
}

func buildQueryParams(keys []string, params map[string]any, encode bool) string {
	if len(keys) == 0 {
		return ""
	}

	var b strings.Builder

	for _, k := range keys {
		val := params[k]
		if val == nil {
			continue
		}

		// 타입 스위치로 슬라이스 여부 판단
		switch v := val.(type) {
		case []string:
			for _, s := range v {
				appendQueryValue(&b, k, s, encode)
			}
		case []int:
			for _, n := range v {
				appendQueryValue(&b, k, strconv.Itoa(n), encode)
			}
		case []int64:
			for _, n := range v {
				appendQueryValue(&b, k, strconv.FormatInt(n, 10), encode)
			}
		case []float64:
			for _, f := range v {
				// 'f', -1 은 가장 정밀하면서도 불필요한 0을 제거한 포맷입니다.
				appendQueryValue(&b, k, strconv.FormatFloat(f, 'f', -1, 64), encode)
			}
		case []bool:
			for _, boolVal := range v {
				appendQueryValue(&b, k, strconv.FormatBool(boolVal), encode)
			}
		case []any:
			// 만약 데이터 소스가 map[string]any라 슬라이스 내부도 any일 경우를 대비
			for _, item := range v {
				if item == nil {
					continue
				}
				appendQueryValue(&b, k, queryValueString(item), encode)
			}

		default:
			appendQueryValue(&b, k, queryValueString(v), encode)
		}
	}

	return b.String()
}

func queryValueString(v any) string {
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

func appendQueryValue(b *strings.Builder, key, value string, encode bool) {
	if b.Len() > 0 {
		b.WriteByte('&')
	}
	if encode {
		b.WriteString(escapeQueryKey(key))
		b.WriteByte('=')
		b.WriteString(escapeQueryValue(value))
		return
	}
	b.WriteString(key)
	b.WriteByte('=')
	b.WriteString(value)
}

func appendKeyValue(b *strings.Builder, key, value string) {
	appendQueryValue(b, key, value, true)
}

func escapeQueryValue(value string) string {
	escaped := url.QueryEscape(value)
	return strings.ReplaceAll(escaped, "+", "%20")
}

func escapeQueryKey(key string) string {
	escaped := escapeQueryValue(key)
	escaped = strings.ReplaceAll(escaped, "%5B", "[")
	escaped = strings.ReplaceAll(escaped, "%5D", "]")
	return escaped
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

		// 2. Value 작성 (타입별 최적화)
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

// JSON 문자열 이스케이프 핵심 함수
const lowerHex = "0123456789abcdef"

// writeEscapedJSONString은 따옴표 없이 문자열 내용만 이스케이프 처리합니다.
func writeEscapedJSONString(b *strings.Builder, s string) {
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
				b.WriteString(`\u00`)
				b.WriteByte(lowerHex[c>>4])
				b.WriteByte(lowerHex[c&0x0f])
			} else {
				b.WriteByte(c)
			}
		}
	}
}

func writeEscapedString(b *strings.Builder, s string) {
	b.WriteByte('"')
	writeEscapedJSONString(b, s)
	b.WriteByte('"')
}
