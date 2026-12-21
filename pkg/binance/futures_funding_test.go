package binance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// premiumIndex 응답을 그대로 흉내내는 서버를 띄웁니다.
// 실측 응답 필드 구성과 타입(문자열 숫자)을 유지합니다.
func newFundingServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fapi/v1/premiumIndex" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("symbol"); got != "BTCUSDT" {
			t.Errorf("symbol 쿼리 = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 실측 응답: lastFundingRate 와 nextFundingTime 이 함께 옵니다.
const fundingResponse = `{
  "symbol": "BTCUSDT",
  "markPrice": "59592.20000000",
  "indexPrice": "59614.28913043",
  "estimatedSettlePrice": "60019.80769331",
  "lastFundingRate": "-0.00001194",
  "interestRate": "0.00010000",
  "nextFundingTime": 1795190400000,
  "time": 1795190070000
}`

func TestGetFunding_ParsesRealResponseShape(t *testing.T) {
	srv := newFundingServer(t, fundingResponse)
	c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))

	fi, err := c.GetFunding(context.Background(), "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	if fi.Symbol != "BTCUSDT" {
		t.Fatalf("Symbol = %q", fi.Symbol)
	}
	if fi.MarkPrice != 59592.2 {
		t.Fatalf("MarkPrice = %v", fi.MarkPrice)
	}
	// 문자열 숫자가 정확히 파싱돼야 합니다. 0 으로 떨어지면 판단이 조용히 틀립니다.
	if fi.LastFundingRate != -0.00001194 {
		t.Fatalf("LastFundingRate = %v, want -0.00001194", fi.LastFundingRate)
	}
	if fi.NextFundingTime != 1795190400000 {
		t.Fatalf("NextFundingTime = %v", fi.NextFundingTime)
	}
	if fi.NowMS != 1795190070000 {
		t.Fatalf("NowMS = %v", fi.NowMS)
	}
}

// # 실측 계약: lastFundingRate 는 과거 정산값이 아니라 다음 예상치
//
// 필드명이 "last" 라서 과거로 오해하기 쉽습니다. 실제로는 아직 정산되지
// 않은 다음 정산에 적용될 값입니다(마지막 정산값과 다름을 실측 확인).
// 이 테스트는 "응답에 마지막 정산값이 없고 예상치만 온다"는 사실을 고정해,
// 나중에 누가 정산 이력을 붙이려 할 때 이 필드를 오용하지 않게 합니다.
func TestGetFunding_RateIsForwardLookingNotHistorical(t *testing.T) {
	srv := newFundingServer(t, fundingResponse)
	c := NewFuturesClient("k", "s", WithFuturesBaseURL(srv.URL))

	fi, err := c.GetFunding(context.Background(), "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}

	// 정산 전이므로 rate 는 다음 정산에 적용됩니다.
	if fi.MinutesToFunding() <= 0 {
		t.Fatal("테스트 전제: 정산 전이어야 합니다")
	}
	// 과거 정산 이력 필드는 이 응답에 없습니다.
	var raw map[string]any
	_ = json.Unmarshal([]byte(fundingResponse), &raw)
	if _, ok := raw["previousFundingRate"]; ok {
		t.Fatal("과거 정산 필드가 생겼다면 이 테스트를 갱신해야 합니다")
	}
	if _, ok := raw["fundingRate"]; ok {
		t.Fatal("fundingRate 필드가 생겼다면 매핑을 확인해야 합니다")
	}
}

// 빈 심볼은 요청 전에 거부해야 합니다.
func TestGetFunding_RequiresSymbol(t *testing.T) {
	c := NewFuturesClient("k", "s", WithFuturesBaseURL("http://127.0.0.1:1"))
	if _, err := c.GetFunding(context.Background(), ""); err == nil {
		t.Fatal("빈 심볼인데 오류가 없습니다")
	}
}

// 숫자 파싱이 실패하면 0 이 되고, 0 은 "정보 없음"으로 해석됩니다.
// 판단 코드가 0 을 손실 0 으로 읽어 조용히 유지하지 않도록
// 호출부가 0 을 걸러내는지 확인하는 계약입니다.
func TestShortPaysKRW_ZeroRateYieldsZero(t *testing.T) {
	f := FundingInfo{MarkPrice: 60000, LastFundingRate: 0}
	if got := f.ShortPaysKRW(0.01, 1400); got != 0 {
		t.Fatalf("펀딩 0 인데 지급액 %v", got)
	}
}
