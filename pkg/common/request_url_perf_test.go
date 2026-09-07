package common

import (
	"strings"
	"testing"
)

var perfURLSink string

func TestPerfURL_LiteralBytes(t *testing.T) {
	for _, tc := range []struct{ name, api, path, query, want string }{
		{"empty", "", "", "", ""},
		{"api_only", "https://api.upbit.com", "", "", "https://api.upbit.com"},
		{"path_only", "", "/v1/orders", "", "/v1/orders"},
		{"query_only", "", "", "market=KRW-BTC", "?market=KRW-BTC"},
		{"no_query", "https://api.upbit.com", "/v1/orders", "", "https://api.upbit.com/v1/orders"},
		{"no_path", "https://api.upbit.com", "", "x=1", "https://api.upbit.com?x=1"},
		{"no_api", "", "/v1/orders", "x=1", "/v1/orders?x=1"},
		{"all_components", "https://api.upbit.com", "/v1/orders", "market=KRW-BTC&state=wait", "https://api.upbit.com/v1/orders?market=KRW-BTC&state=wait"},
		{"double_slash_dot_segments", "https://api.test/", "/v1/.././orders", "q=a%20b&x=+", "https://api.test//v1/.././orders?q=a%20b&x=+"},
		{"no_inserted_slash", "https://api.test", "orders", "", "https://api.testorders"},
		{"query_and_fragment", "https://api.test?old=1#base", "/orders?path=2#fragment", "?raw=#tail", "https://api.test?old=1#base/orders?path=2#fragment??raw=#tail"},
		{"existing_empty_query", "https://api.test?", "#fragment", "", "https://api.test?#fragment"},
		{"opaque_bytes", "a\x00\xff", "/\xfe\n", "\t%zz+ \x80", "a\x00\xff/\xfe\n?\t%zz+ \x80"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildURL(tc.api, tc.path, tc.query); got != tc.want {
				t.Fatalf("BuildURL = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestPerfURL_AllByteValues(t *testing.T) {
	var raw [256]byte
	for i := range raw {
		raw[i] = byte(i)
	}
	for _, tc := range []struct{ name, api, path, query string }{
		{"api", string(raw[:]), "/path", "q=1"},
		{"path", "api", string(raw[:]), "q=1"},
		{"query", "api", "/path", string(raw[:])},
		{"all", string(raw[:]), string(raw[:]), string(raw[:])},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := append([]byte(tc.api), []byte(tc.path)...)
			want = append(want, '?')
			want = append(want, []byte(tc.query)...)
			if got := BuildURL(tc.api, tc.path, tc.query); got != string(want) {
				t.Fatalf("BuildURL = %q; want %q", got, want)
			}
		})
	}
}

func TestPerfURL_AllocationCeiling(t *testing.T) {
	for _, tc := range []struct {
		name, api, path, query string
		ceiling                float64
	}{
		{"short_query", "https://api.upbit.com", "/v1/orders/open", "market=KRW-BTC&state=wait&limit=100&order_by=desc", 1},
		{"short_no_query", "https://api.upbit.com", "/v1/accounts", "", 1},
		{"long_query", "https://api.upbit.com", "/v1/orders/uuids", strings.Repeat("uuids[]=01234567-89ab-cdef-0123-456789abcdef&", 100), 1},
		{"empty", "", "", "", 0},
		{"query_only", "", "", "market=KRW-BTC&state=wait", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Keep the result observable and measure construction, not fixture setup.
			allocs := testing.AllocsPerRun(1000, func() {
				perfURLSink = BuildURL(tc.api, tc.path, tc.query)
			})
			if allocs > tc.ceiling {
				t.Fatalf("BuildURL allocated %.0f times; ceiling %.0f", allocs, tc.ceiling)
			}
		})
	}
}

func BenchmarkPerfURL(b *testing.B) {
	for _, tc := range []struct{ name, api, path, query string }{
		{"short_query", "https://api.upbit.com", "/v1/orders/open", "market=KRW-BTC&state=wait&limit=100&order_by=desc"},
		{"short_no_query", "https://api.upbit.com", "/v1/accounts", ""},
		{"long_query", "https://api.upbit.com", "/v1/orders/uuids", "market=KRW-BTC&" + strings.Repeat("uuids[]=01234567-89ab-cdef-0123-456789abcdef&", 100) + "order_by=desc"},
		{"long_path", "https://api.test/proxy/" + strings.Repeat("tenant/", 32), "/v1/orders/" + strings.Repeat("0123456789abcdef/", 16), "market=KRW-BTC&state=wait"},
		{"empty", "", "", ""},
		{"api_only", "https://api.upbit.com", "", ""},
		{"path_only", "", "/v1/accounts", ""},
		{"query_only", "", "", "market=KRW-BTC&state=wait"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				perfURLSink = BuildURL(tc.api, tc.path, tc.query)
			}
		})
	}
}
