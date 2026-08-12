package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

// ---- 정수 단위 경계 테스트(부동소수 오차 없음) ----

// notionalScaled(= notionalKRW × 1e8) 이 [5e11, 6e11] 안인지.
func TestShouldOrderScaled_Boundaries(t *testing.T) {
	mul := func(krw int64) int64 { return krw * satPerBTC }
	cases := []struct {
		name string
		v    int64
		want bool
	}{
		{"4999원 (최소 미달)", mul(4999), false},
		{"5000원 (최소 딱 맞음)", mul(5000), true},
		{"5999원 (한도 직전)", mul(5999), true},
		{"6000원 (한도 딱 맞음)", mul(6000), true},
		{"6001원 (한도 초과)", mul(6001), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := shouldOrderScaled(c.v); got != c.want {
				t.Fatalf("scaled=%d: want=%v got=%v", c.v, c.want, got)
			}
		})
	}
}

func TestCanAfford_Boundaries(t *testing.T) {
	cases := []struct {
		name string
		krw  float64
		want bool
	}{
		{"4999 (명백히 부족)", 4999, false},
		{"6000 (마진 없음 → 불가)", 6000, false},
		{"6099.99 (마진 미달 → 불가)", 6099.99, false},
		{"6100 (마진 포함 → 가능)", 6100, true},
		{"6100.01 (가능)", 6100.01, true},
		{"100000 (충분)", 100000, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := canAfford(c.krw); got != c.want {
				t.Fatalf("krw=%.2f: want=%v got=%v", c.krw, c.want, got)
			}
		})
	}
}

func TestLiveKeyGate(t *testing.T) {
	cases := []struct {
		name           string
		live           bool
		uA, uS, bA, bS bool
		wantErr        bool
	}{
		{"LIVE 아님 → 모두 비워도 통과", false, false, false, false, false, false},
		{"LIVE 아님 → 절반도 통과", false, true, false, false, false, false},
		{"LIVE + 모두 비움", true, false, false, false, false, true},
		{"LIVE + 업비트 절반", true, true, false, false, false, true},
		{"LIVE + 빗썸 절반", true, false, false, true, false, true},
		{"LIVE + 업비트만 완전", true, true, true, false, false, true},
		{"LIVE + 빗썸만 완전", true, false, false, true, true, true},
		{"LIVE + 네 키 모두 완전", true, true, true, true, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := liveKeyGate(c.live, c.uA, c.uS, c.bA, c.bS)
			if c.wantErr && err == nil {
				t.Fatalf("want error, got nil")
			}
			if !c.wantErr && err != nil {
				t.Fatalf("want nil, got %v", err)
			}
		})
	}
}

// planOrder: 주문가 0 이하 → 에러. 현실적 가격 → notional 항상 [5000,6000](정수 연산, 엄격 상한).
func TestPlanOrder_Boundaries(t *testing.T) {
	for _, cp := range []float64{0, -100, 1, 100, 999} {
		if _, _, _, err := planOrder(cp); err == nil {
			t.Errorf("currentPrice=%.0f: 주문가 0 이하이므로 에러 기대", cp)
		}
	}
	for _, cp := range []float64{5_000_000, 50_000_000, 100_000_000, 150_000_000, 200_000_000, 999_999_999} {
		orderPrice, sats, notional, err := planOrder(cp)
		if err != nil {
			t.Errorf("currentPrice=%.0f: 예기치 못한 에러 %v", cp, err)
			continue
		}
		// 정수 연산이므로 엄격 상한(epsilon 없이) 보장
		if notional > targetNotional {
			t.Errorf("currentPrice=%.0f: notional=%.6f > cap %.0f (상한 위반)", cp, notional, targetNotional)
		}
		if notional < minNotional {
			t.Errorf("currentPrice=%.0f: notional=%.6f < 최소주문액 %.0f", cp, notional, minNotional)
		}
		if orderPrice <= 0 || sats <= 0 {
			t.Errorf("currentPrice=%.0f: orderPrice=%d sats=%d", cp, orderPrice, sats)
		}
		if orderPrice > int64(cp*0.9)+1000 {
			t.Errorf("currentPrice=%.0f: orderPrice=%d 가 90%% 초과", cp, orderPrice)
		}
	}
}

// 정수 설계 증명: float 설계가 6000을 넘기던 가격(1.5억)에서도 엄격히 ≤6000, 오차 없음.
func TestPlanOrder_IntegerExactNoFloatDrift(t *testing.T) {
	const cp = 150_000_000.0 // float 설계에서 notional=6000.0000001 이 나오던 가격
	_, _, notional, err := planOrder(cp)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if notional > 6000.0 {
		t.Fatalf("정수 설계에서도 상한 위반: notional=%.10f", notional)
	}
	if notional < 5000.0 {
		t.Fatalf("최소주문액 미달: notional=%.10f", notional)
	}
}

func TestFindKrw_upbit(t *testing.T) {
	if v, err := findKrwUpbit([]upbit.UnitCurrency{{Currency: "BTC", Balance: "0.5"}, {Currency: "KRW", Balance: "7000"}}); err != nil || v != 7000 {
		t.Fatalf("정상: v=%v err=%v", v, err)
	}
	if _, err := findKrwUpbit([]upbit.UnitCurrency{{Currency: "BTC", Balance: "0.5"}}); err == nil {
		t.Fatal("KRW 없을 때 에러 기대")
	}
	for _, bad := range []string{"abc", "nan", "inf", "+Inf"} {
		if _, err := findKrwUpbit([]upbit.UnitCurrency{{Currency: "KRW", Balance: bad}}); err == nil {
			t.Errorf("Balance=%q 일 때 에러 기대(파싱실패/NaN/Inf)", bad)
		}
	}
}

func TestFindKrw_Bithumb(t *testing.T) {
	if v, err := findKrwBithumb(bithumb.AccountsResponse{{Currency: "KRW", Balance: "8000"}}); err != nil || v != 8000 {
		t.Fatalf("정상: v=%v err=%v", v, err)
	}
	if _, err := findKrwBithumb(bithumb.AccountsResponse{{Currency: "BTC", Balance: "1"}}); err == nil {
		t.Fatal("KRW 없을 때 에러 기대")
	}
	if _, err := findKrwBithumb(bithumb.AccountsResponse{{Currency: "KRW", Balance: "nan"}}); err == nil {
		t.Fatal("NaN 일 때 에러 기대")
	}
}

// ---- LIVE 주문 함수: HTTP 의존 실패 경로도 에러로 종료 ----

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
}

func newStubUpbit(rt rtFunc) *upbit.Client {
	c := upbit.NewClient("ak", "sk")
	c.HttpClient = &http.Client{Transport: rt}
	return c
}

func newStubBithumb(rt rtFunc) *bithumb.Client {
	c := bithumb.NewClient("ak", "sk")
	c.HttpClient = &http.Client{Transport: rt}
	return c
}

func TestTestUpbitOrder_EmptyTickers_ReturnsError(t *testing.T) {
	c := newStubUpbit(func(*http.Request) (*http.Response, error) { return jsonResp(200, `[]`), nil })
	if err := testUpbitOrder(context.Background(), c); err == nil {
		t.Fatal("빈 시세일 때 에러 기대")
	}
}

func TestTestBithumbOrder_EmptyTickers_ReturnsError(t *testing.T) {
	c := newStubBithumb(func(*http.Request) (*http.Response, error) { return jsonResp(200, `[]`), nil })
	if err := testBithumbOrder(context.Background(), c); err == nil {
		t.Fatal("빈 시세일 때 에러 기대")
	}
}

func TestTestUpbitOrder_TickerFetchError_ReturnsError(t *testing.T) {
	c := newStubUpbit(func(*http.Request) (*http.Response, error) {
		return jsonResp(500, `{"error":{"name":"x","message":"boom"}}`), nil
	})
	if err := testUpbitOrder(context.Background(), c); err == nil {
		t.Fatal("시세 조회 에러일 때 에러 기대")
	}
}
