package upbit

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/golang-jwt/jwt/v5"
)

func TestGolden_QueryHash_UsesRawNonEncodedQuery(t *testing.T) {
	params := map[string]any{
		"market": "KRW-BTC",
		"q":      "a b",
	}
	keys := common.SortKeys(params)
	rawQuery := common.BuildQueryParamsRaw(keys, params)
	encodedQuery := common.BuildQueryParams(keys, params)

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

	expectedRawHash := hex.EncodeToString(rawHash[:])
	if queryHash != expectedRawHash {
		t.Fatalf("query_hash mismatch: got %s, want sha512 of raw query %q = %s", queryHash, rawQuery, expectedRawHash)
	}

	if queryHash == hex.EncodeToString(encodedHash[:]) {
		t.Fatalf("query_hash must NOT be sha512 of the url-encoded query %q", encodedQuery)
	}

	if transportQuery != encodedQuery {
		t.Fatalf("transport query mismatch: got %q, want %q", transportQuery, encodedQuery)
	}
}

func TestGolden_JWT_Structure_WithParams(t *testing.T) {
	params := map[string]any{
		"market": "KRW-ETH",
	}

	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", params, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	authHeader := captured.Header.Get("Authorization")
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

	accessKey, _ := claims["access_key"].(string)
	if accessKey != "test-access-key" {
		t.Fatalf("access_key mismatch: got %q, want %q", accessKey, "test-access-key")
	}

	nonce, _ := claims["nonce"].(string)
	if nonce == "" {
		t.Fatal("expected nonce claim to be non-empty")
	}

	queryHashAlg, _ := claims["query_hash_alg"].(string)
	if queryHashAlg != "SHA512" {
		t.Fatalf("query_hash_alg mismatch: got %q, want %q", queryHashAlg, "SHA512")
	}

	queryHash, _ := claims["query_hash"].(string)
	if len(queryHash) != 128 {
		t.Fatalf("expected query_hash hex length 128 (SHA-512), got %d", len(queryHash))
	}
}

func TestGolden_JWT_NoQueryHash_WhenEmptyParams(t *testing.T) {
	params := map[string]any{}

	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", params, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	authHeader := captured.Header.Get("Authorization")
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

	if _, ok := claims["query_hash"]; ok {
		t.Fatal("expected no query_hash claim when params are empty")
	}
	if _, ok := claims["query_hash_alg"]; ok {
		t.Fatal("expected no query_hash_alg claim when params are empty")
	}
	if _, ok := claims["access_key"]; !ok {
		t.Fatal("expected access_key claim")
	}
	if _, ok := claims["nonce"]; !ok {
		t.Fatal("expected nonce claim")
	}
}

func TestGolden_BodyRequest_QueryHashAndBytes(t *testing.T) {
	params := map[string]any{
		"market": "KRW-BTC",
		"side":   "bid",
		"price":  "50000.0",
	}
	keys := common.SortKeys(params)
	rawQuery := common.BuildQueryParamsRaw(keys, params)
	rawHash := sha512.Sum512([]byte(rawQuery))
	expectedHash := hex.EncodeToString(rawHash[:])

	expectedBody, err := common.BuildBodyParams(keys, params)
	if err != nil {
		t.Fatalf("BuildBodyParams: %v", err)
	}

	var captured *http.Request
	var bodyBytes []byte
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		var readErr error
		bodyBytes, readErr = io.ReadAll(req.Body)
		if readErr != nil {
			t.Errorf("read body: %v", readErr)
		}
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoBody(context.Background(), http.MethodPost, true, "/v1/orders", params, &out); err != nil {
		t.Fatalf("DoBody returned error: %v", err)
	}

	if captured.Method != http.MethodPost {
		t.Fatalf("method mismatch: got %s, want POST", captured.Method)
	}
	if captured.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("content-type mismatch: got %q", captured.Header.Get("Content-Type"))
	}
	if string(bodyBytes) != expectedBody {
		t.Fatalf("body mismatch: got %s, want %s", bodyBytes, expectedBody)
	}

	authHeader := captured.Header.Get("Authorization")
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
	if queryHash != expectedHash {
		t.Fatalf("body request query_hash mismatch: got %s, want sha512 of raw query %q = %s", queryHash, rawQuery, expectedHash)
	}

	queryHashAlg, _ := claims["query_hash_alg"].(string)
	if queryHashAlg != "SHA512" {
		t.Fatalf("query_hash_alg mismatch: got %q, want %q", queryHashAlg, "SHA512")
	}
}