package upbit

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestGetDepositChance_MinimumDepositAmount_String_Decodes: A-1 모델 수정 검증.
// Upbit API가 minimum_deposit_amount를 JSON 문자열로 반환해도
// string 필드로 에러 없이 디코딩되어야 합니다.
func TestGetDepositChance_MinimumDepositAmount_String_Decodes(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"currency":"BTC","net_type":"MAINNET","is_deposit_possible":true,"deposit_impossible_reason":"","minimum_deposit_amount":"0.0005","minimum_deposit_confirmations":1,"decimal_precision":8}`), nil
	})

	resp, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{
		Currency: "BTC",
		NetType:  "MAINNET",
	})
	if err != nil {
		t.Fatalf("GetDepositChance returned error: %v", err)
	}
	if resp.Currency != "BTC" {
		t.Fatalf("currency mismatch: got=%q", resp.Currency)
	}
	if resp.MinimumDepositAmount != "0.0005" {
		t.Fatalf("minimum_deposit_amount = %q, want %q", resp.MinimumDepositAmount, "0.0005")
	}
	if !resp.IsDepositPossible || resp.MinimumDepositConfirmations != 1 || resp.DecimalPrecision != 8 {
		t.Fatalf("decoded response mismatch: %+v", resp)
	}
}

// TestGetDepositChance_MinimumDepositAmount_Number_Decodes: 라이브 검증 결과
// Upbit 가 minimum_deposit_amount 를 숫자로 반환함이 확인됨(공식 스키마는 string 이라 표기).
// FlexAmount 는 숫자 토큰도 문자열로 에러 없이 디코딩해야 한다.
func TestGetDepositChance_MinimumDepositAmount_Number_Decodes(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `{"currency":"BTC","net_type":"MAINNET","is_deposit_possible":true,"deposit_impossible_reason":"","minimum_deposit_amount":0.0005,"minimum_deposit_confirmations":1,"decimal_precision":8}`), nil
	})

	resp, err := c.GetDepositChance(context.Background(), &GetDepositChanceRequest{
		Currency: "BTC",
		NetType:  "MAINNET",
	})
	if err != nil {
		t.Fatalf("GetDepositChance returned error: %v", err)
	}
	if resp.MinimumDepositAmount != "0.0005" {
		t.Fatalf("minimum_deposit_amount = %q, want %q", resp.MinimumDepositAmount, "0.0005")
	}
}

// TestListDeposits_MultipleUuids_RepeatedArrayKeys: B-16 배열 키 수정 검증.
// 여러 uuid는 uuids[0]=... 형태가 아니라 uuids[]=... 키가 반복된 형태로 전송됩니다.
func TestListDeposits_MultipleUuids_RepeatedArrayKeys(t *testing.T) {
	var rawQuery string
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		rawQuery = req.URL.RawQuery
		return newResponse(http.StatusOK, `[{"type":"deposit","uuid":"dep-1","currency":"BTC","net_type":"MAINNET","txid":"tx-1","state":"ACCEPTED","created_at":"2023-01-01T00:00:00","done_at":"","amount":"0.1","fee":"0.0","transaction_type":"default"}]`), nil
	})

	deposits, err := c.ListDeposits(context.Background(), &ListDepositsRequest{
		Uuids: []string{"uuid-1", "uuid-2"},
	})
	if err != nil {
		t.Fatalf("ListDeposits returned error: %v", err)
	}
	if len(deposits) != 1 || deposits[0].Uuid != "dep-1" {
		t.Fatalf("decoded deposits mismatch: %+v", deposits)
	}
	if got := strings.Count(rawQuery, "uuids[]="); got != 2 {
		t.Fatalf("expected 2 repeated uuids[]= keys, got %d (raw=%q)", got, rawQuery)
	}
	if !strings.Contains(rawQuery, "uuids[]=uuid-1") || !strings.Contains(rawQuery, "uuids[]=uuid-2") {
		t.Fatalf("missing uuids values in raw query: %q", rawQuery)
	}
	if strings.Contains(rawQuery, "uuids[0]") {
		t.Fatalf("must not use indexed uuids[0] keys, got raw=%q", rawQuery)
	}
}
