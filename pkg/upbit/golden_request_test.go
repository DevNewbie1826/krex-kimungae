package upbit

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

var errInvalidUUID = errors.New("invalid uuid")

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		isDigit := c >= '0' && c <= '9'
		isHexLower := c >= 'a' && c <= 'f'
		isHexUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isHexLower && !isHexUpper {
			return false
		}
	}
	return true
}

// fixedRawQuery1 is the independent fixed raw query string for TestGolden_QueryHash_UsesRawNonEncodedQuery.
// Query: market=KRW-BTC&q=a b (space included, no URL encoding)
const fixedRawQuery1 = "market=KRW-BTC&q=a b"

// fixedRawHash1 is the SHA-512 hex digest of fixedRawQuery1, derived independently from the
// raw query literal, NOT from common.BuildQueryParams or any production serializer.
const fixedRawHash1 = "f8227a13f27133ce19d915a32027964aaba818d81289c5f6a3b2ac9843599e967a13766882ae105e7417af895a57f549579249dfc23d8f894d7afad63db74d81"

// fixedRawQuery2 is the independent fixed raw query string for TestGolden_BodyRequest_QueryHashAndBytes.
// Query: market=KRW-BTC&price=50000.0&side=bid
const fixedRawQuery2 = "market=KRW-BTC&price=50000.0&side=bid"

// fixedRawHash2 is the SHA-512 hex digest of fixedRawQuery2, derived independently from the
// raw query literal, NOT from common.BuildQueryParams or any production serializer.
const fixedRawHash2 = "b62cbd218db6714915cdc77878fc844e3793d6a51b6175da53be92fd997c971a044b18cad2f00d03835aa210fa2a4260923ee746ec0027f07a07676a9569dc62"

// fixedBodyRequest is the expected JSON body for TestGolden_BodyRequest_QueryHashAndBytes.
const fixedBodyRequest = `{"market":"KRW-BTC","price":"50000.0","side":"bid"}`

func parseJWT(t *testing.T, authHeader string) *jwt.Token {
	t.Helper()
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("Authorization header without Bearer prefix: %q", authHeader)
	}
	token, err := jwt.Parse(strings.TrimPrefix(authHeader, "Bearer "), func(token *jwt.Token) (any, error) {
		return []byte("test-secret-key"), nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		t.Fatalf("JWT verification failed: %v", err)
	}
	return token
}

func TestGolden_QueryHash_UsesRawNonEncodedQuery(t *testing.T) {
	rawQuery := fixedRawQuery1
	expectedRawHash := fixedRawHash1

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
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", map[string]any{
		"market": "KRW-BTC",
		"q":      "a b",
	}, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	if authHeader == "" {
		t.Fatal("expected Authorization header")
	}

	token := parseJWT(t, authHeader)
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type: %T", token.Claims)
	}

	queryHash, _ := claims["query_hash"].(string)
	if queryHash == "" {
		t.Fatal("expected query_hash claim in JWT payload")
	}

	if queryHash != expectedRawHash {
		t.Fatalf("query_hash mismatch: got %s, want sha512 of raw query %q = %s", queryHash, rawQuery, expectedRawHash)
	}

	// verify it's NOT the hash of the URL-encoded query
	encodedQuery := "market=KRW-BTC&q=a%20b"
	eh := sha512.Sum512([]byte(encodedQuery))
	if queryHash == hex.EncodeToString(eh[:]) {
		t.Fatalf("query_hash must NOT be sha512 of the url-encoded query %q", encodedQuery)
	}

	if transportQuery != encodedQuery {
		t.Fatalf("transport query mismatch: got %q, want %q", transportQuery, encodedQuery)
	}
}

func TestGolden_JWT_Structure_WithParams(t *testing.T) {
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", map[string]any{
		"market": "KRW-ETH",
	}, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	authHeader := captured.Header.Get("Authorization")
	if authHeader == "" {
		t.Fatal("expected Authorization header")
	}

	token := parseJWT(t, authHeader)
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
	if !isUUID(nonce) {
		t.Fatalf("nonce is not a UUID shape: %q", nonce)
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
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoQuery(context.Background(), http.MethodGet, true, "/v1/accounts", map[string]any{}, &out); err != nil {
		t.Fatalf("DoQuery returned error: %v", err)
	}

	authHeader := captured.Header.Get("Authorization")
	if authHeader == "" {
		t.Fatal("expected Authorization header")
	}

	token := parseJWT(t, authHeader)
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
	nonce, _ := claims["nonce"].(string)
	if nonce == "" {
		t.Fatal("expected nonce claim to be non-empty")
	}
	if !isUUID(nonce) {
		t.Fatalf("nonce is not a UUID shape: %q", nonce)
	}
}

func TestGolden_BodyRequest_QueryHashAndBytes(t *testing.T) {
	rawQuery := fixedRawQuery2
	expectedRawHash := fixedRawHash2
	expectedBody := fixedBodyRequest

	var captured *http.Request
	var bodyBytes []byte
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		var readErr error
		bodyBytes, readErr = io.ReadAll(req.Body)
		if readErr != nil {
			t.Fatalf("read body: %v", readErr)
		}
		return newResponse(http.StatusOK, `{"ok":true}`), nil
	})

	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.DoBody(context.Background(), http.MethodPost, true, "/v1/orders", map[string]any{
		"market": "KRW-BTC",
		"side":   "bid",
		"price":  "50000.0",
	}, &out); err != nil {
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

	token := parseJWT(t, authHeader)
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type: %T", token.Claims)
	}

	queryHash, _ := claims["query_hash"].(string)
	if queryHash != expectedRawHash {
		t.Fatalf("body request query_hash mismatch: got %s, want sha512 of raw query %q = %s", queryHash, rawQuery, expectedRawHash)
	}

	queryHashAlg, _ := claims["query_hash_alg"].(string)
	if queryHashAlg != "SHA512" {
		t.Fatalf("query_hash_alg mismatch: got %q, want %q", queryHashAlg, "SHA512")
	}
}
