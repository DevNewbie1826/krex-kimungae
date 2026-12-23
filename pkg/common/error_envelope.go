package common

// isErrorEnvelope reports whether body starts with a JSON object whose first
// key is "error" mapping to an object whose first key is "name" or "message"
// with a non-empty string value, e.g. {"error":{"name":"...","message":"..."}}.
//
// 2xx responses are normally decoded directly, but Bithumb/Upbit return this
// envelope with HTTP 200 when they reject a request. Checking only the leading
// bytes keeps ordinary responses (arrays, objects without this shape) cheap and
// allocation-free, and avoids consulting ErrorDecoder for responses that merely
// mention "error" or carry a non-envelope "error" value.
func isErrorEnvelope(body []byte) bool {
	rest := skipJSONSpace(body)
	if len(rest) == 0 || rest[0] != '{' {
		return false
	}
	rest, ok := afterJSONKey(skipJSONSpace(rest[1:]), "error")
	if !ok {
		return false
	}
	rest = skipJSONSpace(rest)
	if len(rest) == 0 || rest[0] != ':' {
		return false
	}
	rest = skipJSONSpace(rest[1:])
	if len(rest) == 0 || rest[0] != '{' {
		return false
	}
	rest = skipJSONSpace(rest[1:])
	if next, ok := afterJSONKey(rest, "name"); ok {
		rest = next
	} else if next, ok := afterJSONKey(rest, "message"); ok {
		rest = next
	} else {
		return false
	}
	rest = skipJSONSpace(rest)
	if len(rest) == 0 || rest[0] != ':' {
		return false
	}
	rest = skipJSONSpace(rest[1:])
	return len(rest) >= 2 && rest[0] == '"' && rest[1] != '"'
}

func afterJSONKey(b []byte, key string) ([]byte, bool) {
	if len(b) < len(key)+2 || b[0] != '"' || b[len(key)+1] != '"' {
		return nil, false
	}
	for i := 0; i < len(key); i++ {
		if b[i+1] != key[i] {
			return nil, false
		}
	}
	return b[len(key)+2:], true
}

func skipJSONSpace(b []byte) []byte {
	for len(b) > 0 {
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			b = b[1:]
		default:
			return b
		}
	}
	return b
}
