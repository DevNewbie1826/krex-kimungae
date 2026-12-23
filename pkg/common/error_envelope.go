package common

import "bytes"

// isErrorEnvelope reports whether body is a JSON object with a top-level
// "error" member whose value is a JSON object, e.g.
// {"error":{"name":"...","message":"..."}}.
//
// 2xx responses are normally decoded directly, but Bithumb/Upbit return this
// envelope with HTTP 200 when they reject a request. The check is
// allocation-free: arrays and other non-objects return after the first
// non-space byte, and the top-level key scanner skips values without copying
// them, using bytes.IndexByte for strings and containers.
func isErrorEnvelope(body []byte) bool {
	i := skipJSONSpaceIndex(body, 0)
	if i >= len(body) || body[i] != '{' {
		return false
	}

	i = skipJSONSpaceIndex(body, i+1)
	for i < len(body) {
		if body[i] == '}' {
			return false
		}
		if body[i] != '"' {
			return false
		}
		keyStart := i + 1
		next, ok := skipJSONString(body, i)
		if !ok {
			return false
		}
		keyEnd := next - 1
		i = skipJSONSpaceIndex(body, next)
		if i >= len(body) || body[i] != ':' {
			return false
		}
		i = skipJSONSpaceIndex(body, i+1)
		if keyEnd-keyStart == 5 && isErrorKey(body[keyStart:keyEnd]) {
			if i < len(body) && body[i] == '{' {
				return true
			}
		}
		next, ok = skipJSONValue(body, i)
		if !ok {
			return false
		}
		i = skipJSONSpaceIndex(body, next)
		if i >= len(body) {
			return false
		}
		switch body[i] {
		case ',':
			i = skipJSONSpaceIndex(body, i+1)
		case '}':
			return false
		default:
			return false
		}
	}
	return false
}

func isErrorKey(key []byte) bool {
	return len(key) == 5 &&
		key[0] == 'e' && key[1] == 'r' && key[2] == 'r' && key[3] == 'o' && key[4] == 'r'
}

func skipJSONSpaceIndex(b []byte, i int) int {
	for i < len(b) {
		switch b[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

func skipJSONString(b []byte, i int) (int, bool) {
	i++ // skip opening quote
	for i < len(b) {
		j := bytes.IndexByte(b[i:], '"')
		if j < 0 {
			return 0, false
		}
		quote := i + j
		backslashes := 0
		for k := quote - 1; k >= i && b[k] == '\\'; k-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return quote + 1, true
		}
		i = quote + 1
	}
	return 0, false
}

func skipJSONValue(b []byte, i int) (int, bool) {
	i = skipJSONSpaceIndex(b, i)
	if i >= len(b) {
		return 0, false
	}
	switch b[i] {
	case '"':
		return skipJSONString(b, i)
	case '{', '[':
		depth := 0
		plain := 0
		for i < len(b) {
			switch b[i] {
			case '"':
				plain = 0
				next, ok := skipJSONString(b, i)
				if !ok {
					return 0, false
				}
				i = next
			case '{', '[':
				plain = 0
				depth++
				i++
			case '}', ']':
				plain = 0
				depth--
				i++
				if depth == 0 {
					return i, true
				}
			default:
				plain++
				i++
				if plain >= 32 {
					j := bytes.IndexAny(b[i:], `"{}[]`)
					if j < 0 {
						return 0, false
					}
					i += j
					plain = 0
				}
			}
		}
		return 0, false
	default:
		start := i
		for i < len(b) {
			switch b[i] {
			case ',', '}', ']', ' ', '\t', '\r', '\n':
				return i, i > start
			default:
				i++
			}
		}
		return i, i > start
	}
}
