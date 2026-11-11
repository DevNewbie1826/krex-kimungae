package bithumb

import (
	"crypto/sha512"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	common "github.com/DevNewbie1826/krex/pkg/common"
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
				name: "different hash input",
				params: map[string]any{"currency": "BTC"},
				query:  "currency=BTC",
				body:   `{"currency":"BTC"}`,
			},
		} {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				keys := common.SortKeys(tc.params)
				wantQuery := common.BuildQueryParams(keys, tc.params)

				digest := sha512.Sum512([]byte(wantQuery))
				wantHash := hex.EncodeToString(digest[:])

				var auth, query, body string
				client := newStubClient(func(req *http.Request) (*http.Response, error) {
					auth = req.Header.Get("Authorization")
					if req.Method == http.MethodGet {
						query = req.URL.RawQuery
					}
					if req.Body != nil {
						data, err := ioReadAll(req.Body)
						if err != nil {
							t.Fatalf("read request body: %v", err)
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
					if query != tc.query {
						t.Fatalf("GET wire: query=%q want=%q", query, tc.query)
					}
				} else if query != "" || body != tc.body {
					t.Fatalf("POST wire: query=%q body=%q, want body=%q", query, body, tc.body)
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
					qh, ok := claims["query_hash"].(string)
					if !ok {
						t.Fatalf("query_hash missing from claims: %v", claims)
					}
					if qh != wantHash {
						t.Fatalf("query_hash = %q, want SHA512(%q) = %q", qh, wantQuery, wantHash)
					}
					qhAlg, ok := claims["query_hash_alg"].(string)
					if !ok {
						t.Fatalf("query_hash_alg missing from claims: %v", claims)
					}
					if qhAlg != "SHA512" {
						t.Fatalf("query_hash_alg = %q, want %q", qhAlg, "SHA512")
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

func ioReadAll(r io.Reader) ([]byte, error) {
	buf := make([]byte, 0, 64)
	for {
		var tmp [1]byte
		n, err := r.Read(tmp[:])
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	return buf, nil
}