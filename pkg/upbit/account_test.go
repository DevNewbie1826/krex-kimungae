package upbit

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestGetAccounts_AuthGET_AuthorizationHeader_Decodes(t *testing.T) {
	var captured *http.Request
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return newResponse(http.StatusOK, `[{"currency":"KRW","balance":"1000000.0","locked":"0.0","avg_buy_price":"0","avg_buy_price_modified":false,"unit_currency":"KRW"}]`), nil
	})

	accounts, err := c.GetAccounts(context.Background())
	if err != nil {
		t.Fatalf("GetAccounts returned error: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}
	if accounts[0].Currency != "KRW" || accounts[0].Balance != "1000000.0" {
		t.Fatalf("decoded account mismatch: %+v", accounts[0])
	}

	if captured == nil {
		t.Fatal("expected transport to be called")
	}
	if captured.Method != http.MethodGet || captured.URL.Path != "/v1/accounts" {
		t.Fatalf("request mismatch: %s %s", captured.Method, captured.URL.Path)
	}
	authHeader := captured.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") || len(authHeader) <= len("Bearer ") {
		t.Fatalf("expected JWT Authorization header, got=%q", authHeader)
	}
}
