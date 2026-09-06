package common

import "strings"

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
