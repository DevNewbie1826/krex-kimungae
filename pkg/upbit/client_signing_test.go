package upbit

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/golang-jwt/jwt/v5"
)

// TestSigner_QueryHash_UsesRawNonEncodedQuery: B-15 수정 검증.
// 공백이 포함된 쿼리 값에서도 signer의 query_hash는 URL 인코딩 전 RAW 쿼리
// 문자열의 sha512 여야 하며, url-encoded 형태의 sha512와 달라야 합니다.
func TestSigner_QueryHash_UsesRawNonEncodedQuery(t *testing.T) {
	params := map[string]any{
		"market": "KRW-BTC",
		"q":      "a b", // 공백 포함 값 → 인코딩 전후 쿼리 문자열이 달라짐
	}
	keys := common.SortKeys(params)
	rawQuery := common.BuildQueryParamsRaw(keys, params)  // "market=KRW-BTC&q=a b"
	encodedQuery := common.BuildQueryParams(keys, params) // "market=KRW-BTC&q=a%20b"

	rawHash := sha512.Sum512([]byte(rawQuery))
	encodedHash := sha512.Sum512([]byte(encodedQuery))

	var authHeader string
	var transportQuery string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		authHeader = req.Header.Get("Authorization")
		transportQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", params, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	if authHeader == "" {
		t.Fatal("expected Authorization header")
	}
	token, err := jwt.Parse(strings.TrimPrefix(authHeader, "Bearer "), func(t *jwt.Token) (any, error) {
		return []byte("test-secret-key"), nil
	})
	if err != nil {
		t.Fatalf("parse JWT: %v", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type: %T", token.Claims)
	}
	queryHash, _ := claims["query_hash"].(string)
	if queryHash == "" {
		t.Fatal("expected query_hash claim in JWT payload")
	}
	if queryHash != hex.EncodeToString(rawHash[:]) {
		t.Fatalf("query_hash = %s, want sha512 of raw query %q = %s", queryHash, rawQuery, hex.EncodeToString(rawHash[:]))
	}
	if queryHash == hex.EncodeToString(encodedHash[:]) {
		t.Fatalf("query_hash must NOT be sha512 of the url-encoded query %q", encodedQuery)
	}
	if transportQuery != encodedQuery {
		t.Fatalf("transport query = %q, want url-encoded %q", transportQuery, encodedQuery)
	}
}
