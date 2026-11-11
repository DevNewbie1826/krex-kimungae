package bithumb

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGoldenRequest_BithumbSigning(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, tc := range []struct {
			name   string
			params map[string]any
			query  string
			body   string
		}{
			{
				name:   "empty params",
				params: map[string]any{},
				query:  "",
				body:   "",
			},
			{
				name: "simple params",
				params: map[string]any{
					"currency": "KRW",
				},
				query: "currency=KRW",
				body:  `{"currency":"KRW"}`,
			},
			{
				name: "escaped arrays",
				params: map[string]any{
					"currency": "KRW /+",
					"uuids[]":  []string{"a b", "c+d"},
				},
				query: "currency=KRW%20%2F%2B&uuids[]=a%20b&uuids[]=c%2Bd",
				body:  `{"currency":"KRW /+","uuids[]":["a b","c+d"]}`,
			},
			{
				name:   "different hash input",
				params: map[string]any{"currency": "BTC"},
				query:  "currency=BTC",
				body:   `{"currency":"BTC"}`,
			},
		} {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				var auth, query, body string
				client := newStubClient(func(req *http.Request) (*http.Response, error) {
					auth = req.Header.Get("Authorization")
					query = req.URL.RawQuery
					if req.Body != nil {
						data, err := io.ReadAll(req.Body)
						if err != nil {
							return nil, err
						}
						body = string(data)
					}
					return newResponse(http.StatusOK, `{}`), nil
				})

				var result map[string]any
				before := time.Now().UnixMilli()
				var err error
				if method == http.MethodGet {
					err = client.DoQuery(context.Background(), method, true, "/v1/withdraws", tc.params, &result)
				} else {
					err = client.DoBody(context.Background(), method, true, "/v1/withdraws/coin", tc.params, &result)
				}
				after := time.Now().UnixMilli()
				if err != nil {
					t.Fatal(err)
				}

				if method == http.MethodGet {
					if query != tc.query || body != "" {
						t.Fatalf("GET wire: query=%q body=%q, want query=%q", query, body, tc.query)
					}
				} else {
					if query != "" || body != tc.body {
						t.Fatalf("POST wire: query=%q body=%q, want body=%q", query, body, tc.body)
					}
				}

				if !strings.HasPrefix(auth, "Bearer ") {
					t.Fatalf("missing Bearer authorization: %q", auth)
				}
				token := strings.TrimPrefix(auth, "Bearer ")

				verifyJWTSignature(t, token, "test-secret-key")

				claims := decodeJWTClaims(t, token)
				if claims["access_key"] != "test-api-key" {
					t.Fatalf("access_key = %v, want %q", claims["access_key"], "test-api-key")
				}

				nonce, ok := claims["nonce"].(string)
				if !ok {
					t.Fatalf("nonce = %v", claims["nonce"])
				}
				if _, err := uuid.Parse(nonce); err != nil {
					t.Fatalf("invalid nonce: %v", err)
				}

				ts, ok := claims["timestamp"].(float64)
				if !ok || ts != float64(int64(ts)) || ts < float64(before) || ts > float64(after) {
					t.Fatalf("timestamp = %v, want integer milliseconds in [%d, %d]", claims["timestamp"], before, after)
				}

				if len(tc.params) > 0 {
					digest := sha512.Sum512([]byte(tc.query))
					if claims["query_hash"] != hex.EncodeToString(digest[:]) || claims["query_hash_alg"] != "SHA512" {
						t.Fatalf("query hash claims = %v, want SHA512 of %q", claims, tc.query)
					}
				} else {
					if _, ok := claims["query_hash"]; ok {
						t.Fatalf("unexpected query_hash: %v", claims)
					}
					if _, ok := claims["query_hash_alg"]; ok {
						t.Fatalf("unexpected query_hash_alg: %v", claims)
					}
				}
			})
		}
	}
}
