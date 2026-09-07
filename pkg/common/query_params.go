package common

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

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

		// Encode only when a value is emitted, and reuse it within this key visit.
		keyEncoded := false

		switch v := val.(type) {
		case []string:
			for _, s := range v {
				appendQueryValueCached(&b, &k, s, encode, &keyEncoded)
			}
		case []int:
			for _, n := range v {
				appendQueryValueCached(&b, &k, strconv.Itoa(n), encode, &keyEncoded)
			}
		case []int64:
			for _, n := range v {
				appendQueryValueCached(&b, &k, strconv.FormatInt(n, 10), encode, &keyEncoded)
			}
		case []float64:
			for _, f := range v {
				// 'f', -1 은 가장 정밀하면서도 불필요한 0을 제거한 포맷입니다.
				appendQueryValueCached(&b, &k, strconv.FormatFloat(f, 'f', -1, 64), encode, &keyEncoded)
			}
		case []bool:
			for _, boolVal := range v {
				appendQueryValueCached(&b, &k, strconv.FormatBool(boolVal), encode, &keyEncoded)
			}
		case []any:
			// 만약 데이터 소스가 map[string]any라 슬라이스 내부도 any일 경우를 대비
			for _, item := range v {
				if item == nil {
					continue
				}
				appendQueryValueCached(&b, &k, queryValueString(item), encode, &keyEncoded)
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

func appendQueryValueCached(b *strings.Builder, key *string, value string, encode bool, keyEncoded *bool) {
	if b.Len() > 0 {
		b.WriteByte('&')
	}
	if encode {
		if !*keyEncoded {
			*key = escapeQueryKey(*key)
			*keyEncoded = true
		}
		b.WriteString(*key)
		b.WriteByte('=')
		b.WriteString(escapeQueryValue(value))
		return
	}
	b.WriteString(*key)
	b.WriteByte('=')
	b.WriteString(value)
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
