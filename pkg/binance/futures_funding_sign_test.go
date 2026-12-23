package binance_test

import (
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

// #16: Binance positionRisk 의 positionAmt 는 숏 포지션에서 음수로 옵니다.
// 호출자가 그 값을 부호 그대로 넘겨도 양수 qty 와 같은 지급액이 나와야 합니다.
func TestFundingInfo_ShortPaysKRW_NegativeQtyMatchesPositive(t *testing.T) {
	f := binance.FundingInfo{MarkPrice: 60000, LastFundingRate: 0.0001}

	if got := f.ShortPaysKRW(0.01, 1400); got != -84 {
		t.Fatalf("ShortPaysKRW(0.01, 1400) = %v, want -84", got)
	}
	if got := f.ShortPaysKRW(-0.01, 1400); got != -84 {
		t.Fatalf("ShortPaysKRW(-0.01, 1400) = %v, want -84", got)
	}
}

// 양수 qty 의 지급액은 기존 공식 그대로이고, 부호만 바꾼 음수 qty 도 같은 값을 냅니다.
func TestFundingInfo_ShortPaysKRW_PositiveQtyTable(t *testing.T) {
	cases := []struct {
		name    string
		funding binance.FundingInfo
		qty     float64
		usdkrw  float64
		want    float64
	}{
		{
			name:    "양수 rate 는 숏이 받으므로 음수",
			funding: binance.FundingInfo{MarkPrice: 60000, LastFundingRate: 0.0001},
			qty:     0.5,
			usdkrw:  1400,
			want:    -4200,
		},
		{
			name:    "qty 1 기준 지급액",
			funding: binance.FundingInfo{MarkPrice: 60000, LastFundingRate: 0.0001},
			qty:     1,
			usdkrw:  1400,
			want:    -8400,
		},
		{
			name:    "음수 rate 는 숏이 내므로 양수",
			funding: binance.FundingInfo{MarkPrice: 50000, LastFundingRate: -0.0002},
			qty:     0.1,
			usdkrw:  1350,
			want:    1350,
		},
		{
			name:    "다른 markPrice 와 usdkrw",
			funding: binance.FundingInfo{MarkPrice: 64000, LastFundingRate: 0.0009765625},
			qty:     0.25,
			usdkrw:  1400,
			want:    -21875,
		},
		{
			name:    "음수 rate 와 다른 markPrice, usdkrw",
			funding: binance.FundingInfo{MarkPrice: 42000, LastFundingRate: -0.00015},
			qty:     0.3,
			usdkrw:  1380,
			want:    2608.2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.funding.ShortPaysKRW(tc.qty, tc.usdkrw)
			if got != tc.want {
				t.Fatalf("ShortPaysKRW(%v, %v) = %v, want %v", tc.qty, tc.usdkrw, got, tc.want)
			}
			if neg := tc.funding.ShortPaysKRW(-tc.qty, tc.usdkrw); neg != tc.want {
				t.Fatalf("ShortPaysKRW(%v, %v) = %v, want %v (음수 qty 는 양수와 같아야 함)", -tc.qty, tc.usdkrw, neg, tc.want)
			}
		})
	}
}

func TestFundingInfo_ShortPaysKRW_ZeroQtyIsZero(t *testing.T) {
	f := binance.FundingInfo{MarkPrice: 60000, LastFundingRate: 0.0001}
	if got := f.ShortPaysKRW(0, 1400); got != 0 {
		t.Fatalf("ShortPaysKRW(0, 1400) = %v, want 0", got)
	}
}
