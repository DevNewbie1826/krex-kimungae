package common

func BuildURL(api, path, query string) string {
	if query != "" {
		return api + path + "?" + query
	}

	return api + path
}
