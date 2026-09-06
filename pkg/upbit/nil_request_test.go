package upbit

import (
	"context"
	"net/http"
	"testing"
)

// TestNilRequest_ReturnsError_NoPanic: B-20 nil 요청 가드 검증.
// nil *Request를 전달하면 패닉 없이 에러를 반환해야 합니다.
func TestNilRequest_ReturnsError_NoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("nil request caused panic: %v", r)
		}
	}()

	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		t.Fatal("transport must not be called for nil request")
		return nil, nil
	})

	ctx := context.Background()

	if _, err := c.GetDepositChance(ctx, nil); err == nil {
		t.Fatal("GetDepositChance(nil) must return error")
	}
	if _, err := c.ListDeposits(ctx, nil); err == nil {
		t.Fatal("ListDeposits(nil) must return error")
	}
	if _, err := c.NewOrder(ctx, nil); err == nil {
		t.Fatal("NewOrder(nil) must return error")
	}
	if _, err := c.ListCandlesDays(ctx, nil); err == nil {
		t.Fatal("ListCandlesDays(nil) must return error")
	}
}
