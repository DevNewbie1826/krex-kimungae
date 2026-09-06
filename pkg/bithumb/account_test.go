package bithumb

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestGetAccounts_AuthenticatedGET_SignatureAndDecode(t *testing.T) {
	var authHeader string
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		authHeader = req.Header.Get("Authorization")
		return newResponse(http.StatusOK, `[
			{"currency":"KRW","balance":"1000000.0","locked":"0.0","avg_buy_price":"0","avg_buy_price_modified":false,"unit_currency":"KRW"},
			{"currency":"BTC","balance":"0.5123","locked":"0.01","avg_buy_price":"42000000","avg_buy_price_modified":false,"unit_currency":"KRW"}
		]`), nil
	})

	resp, err := client.GetAccounts(context.Background())
	if err != nil {
		t.Fatalf("GetAccounts returned error: %v", err)
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing Bithumb Authorization header: got=%q", authHeader)
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	verifyJWTSignature(t, token, "test-secret-key")
	claims := decodeJWTClaims(t, token)
	if claims["access_key"] != "test-api-key" {
		t.Errorf("JWT access_key mismatch: got=%v", claims["access_key"])
	}
	if _, ok := claims["nonce"]; !ok {
		t.Errorf("JWT nonce missing: %v", claims)
	}
	if _, ok := claims["timestamp"]; !ok {
		t.Errorf("JWT timestamp missing: %v", claims)
	}
	// GetAccounts는 쿼리 파라미터가 없으므로 query_hash가 없어야 합니다.
	if _, ok := claims["query_hash"]; ok {
		t.Errorf("unexpected query_hash for param-less auth GET: %v", claims)
	}
	if len(resp) != 2 {
		t.Fatalf("decoded %d accounts, want 2", len(resp))
	}
	if resp[0].Currency != "KRW" || resp[0].Balance != "1000000.0" {
		t.Errorf("decoded account mismatch: %+v", resp[0])
	}
	if resp[1].Currency != "BTC" || resp[1].Balance != "0.5123" || resp[1].AvgBuyPrice != "42000000" {
		t.Errorf("decoded BTC account mismatch: %+v", resp[1])
	}
}
