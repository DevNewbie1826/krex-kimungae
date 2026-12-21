package binance

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestListFuturesKlines_ArrayParsing 은 배열 응답이 필드 순서대로 매핑되는지 고정합니다.
// 순서가 틀어지면 close 자리에 high 가 들어가도 타입이 같아 컴파일은 통과합니다.
// 김프 계산은 close 를 쓰므로, 여기서 값을 못 박지 않으면 조용히 오염됩니다.
func TestListFuturesKlines_ArrayParsing(t *testing.T) {
	const body = `[
		[1763942400000,"61300.10","61400.20","61200.30","61350.40","123.456",1763942459999,"7570000.5",421,"50.1","3070000.2","0"],
		[1763942460000,"61350.40","61450.50","61310.60","61400.70","234.567",1763942519999,"14400000.7",512,"100.2","6150000.3","0"]
	]`

	c := newFuturesTestClient(t, func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/fapi/v1/klines") {
			t.Errorf("예상 밖 경로: %s", req.URL.Path)
		}
		if got := req.URL.Query().Get("symbol"); got != "BTCUSDT" {
			t.Errorf("symbol = %q; BTCUSDT 여야 합니다", got)
		}
		if got := req.URL.Query().Get("interval"); got != "1m" {
			t.Errorf("interval = %q; 1m 이어야 합니다", got)
		}
		return newResponse(http.StatusOK, body), nil
	})

	rows, err := c.ListFuturesKlines(context.Background(), &ListFuturesKlinesRequest{
		Symbol: "BTCUSDT", Interval: "1m", Limit: 2,
	})
	if err != nil {
		t.Fatalf("ListFuturesKlines: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("행 %d개; 2개여야 합니다", len(rows))
	}

	got := rows[0]
	want := FuturesKline{
		Symbol: "BTCUSDT", Interval: "1m",
		OpenTime: 1763942400000, CloseTime: 1763942459999,
		Open: 61300.10, High: 61400.20, Low: 61200.30, Close: 61350.40,
		Volume: 123.456, QuoteAssetVolume: 7570000.5, Trades: 421,
	}
	if got != want {
		t.Errorf("첫 행이 다릅니다.\n got: %+v\nwant: %+v", got, want)
	}

	// 두 번째 행의 close 도 확인합니다 — 첫 행만 맞고 나머지가 밀릴 수 있습니다.
	if rows[1].Close != 61400.70 {
		t.Errorf("둘째 행 Close = %v; 61400.70 이어야 합니다", rows[1].Close)
	}
	if rows[1].OpenTime != 1763942460000 {
		t.Errorf("둘째 행 OpenTime = %v; 1763942460000 이어야 합니다", rows[1].OpenTime)
	}
}

// TestListFuturesKlines_ShortRow 는 필드가 모자란 행을 0 으로 채우지 않고 거부하는지 봅니다.
// 0 으로 채우면 김프가 -100% 로 계산되거나 NaN 이 됩니다.
func TestListFuturesKlines_ShortRow(t *testing.T) {
	c := newFuturesTestClient(t, func(*http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, `[[1763942400000,"1","2","0.5","1.5","10"]]`), nil
	})

	_, err := c.ListFuturesKlines(context.Background(), &ListFuturesKlinesRequest{
		Symbol: "BTCUSDT", Interval: "1m",
	})
	if err == nil {
		t.Fatal("필드가 모자란 행을 통과시켰습니다")
	}
	if !strings.Contains(err.Error(), "형식") {
		t.Errorf("에러가 형식 문제를 알려야 합니다: %v", err)
	}
}

// TestListFuturesKlines_MissingParams 는 요청 전에 필수 파라미터를 막는지 봅니다.
func TestListFuturesKlines_MissingParams(t *testing.T) {
	c := NewFuturesClient("", "")
	for _, tc := range []struct {
		name string
		req  *ListFuturesKlinesRequest
	}{
		{"nil", nil},
		{"no symbol", &ListFuturesKlinesRequest{Interval: "1m"}},
		{"no interval", &ListFuturesKlinesRequest{Symbol: "BTCUSDT"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := c.ListFuturesKlines(context.Background(), tc.req); err == nil {
				t.Fatal("에러가 나야 합니다")
			}
		})
	}
}
