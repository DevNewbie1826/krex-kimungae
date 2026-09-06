package common

import "testing"

func TestBuildURL_PreservesLiteralComponents(t *testing.T) {
	for _, tc := range []struct{ api, path, query, want string }{
		{"https://api.test/", "/v1/../orders", "q=a%20b&x=+", "https://api.test//v1/../orders?q=a%20b&x=+"},
		{"https://api.test?old=1", "#fragment", "?raw", "https://api.test?old=1#fragment??raw"},
		{"", "", "q=1", "?q=1"},
		{"", "", "", ""},
	} {
		t.Run(tc.want, func(t *testing.T) {
			got := BuildURL(tc.api, tc.path, tc.query)
			if got != tc.want {
				t.Fatalf("url: got=%q want=%q", got, tc.want)
			}
		})
	}
}
