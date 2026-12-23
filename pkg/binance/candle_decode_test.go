package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// kline1000Body 는 /api/v3/klines 최대 limit(1000) 응답을 만듭니다.
// 각 행은 Binance 스팟 캔들 12원소 배열입니다.
func kline1000Body() string {
	var b strings.Builder
	b.Grow(1000 * 190)
	b.WriteByte('[')
	for i := 0; i < 1000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		open := int64(1499040000000) + int64(i)*60000
		closeTime := open + 59999
		fmt.Fprintf(&b, `[%d,"0.01634790","0.80000000","0.01575800","0.01577100","148976.11427815",%d,"2434.19055334",308,"1756.87402397","28.46694368","0"]`, open, closeTime)
	}
	b.WriteByte(']')
	return b.String()
}

// BenchmarkListCandles1000 은 1000행 캔들 응답의 전체 ListCandles 경로를 잽니다.
// 실행: go test -run '^$' -bench BenchmarkListCandles1000 -benchmem -benchtime=500ms -count=3 ./pkg/binance
func BenchmarkListCandles1000(b *testing.B) {
	body := kline1000Body()
	c := NewClient("", "")
	c.HttpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})}
	req := &ListCandlesRequest{Symbol: "BTCUSDT", Interval: Interval1m, Limit: 1000}
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		candles, err := c.ListCandles(ctx, req)
		if err != nil {
			b.Fatal(err)
		}
		if len(candles) != 1000 {
			b.Fatalf("len = %d, want 1000", len(candles))
		}
	}
}

// unmarshalKlineReferenceInto 는 기존 필드별 json.Unmarshal 구현을 테스트 기준으로 옮긴 것입니다.
func unmarshalKlineReferenceInto(k *Kline, data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) < 11 {
		return fmt.Errorf("kline 응답은 최소 11개 원소가 필요합니다 (받은 개수: %d)", len(raw))
	}
	fields := []struct {
		index int
		dest  any
	}{
		{0, &k.OpenTime},
		{1, &k.Open},
		{2, &k.High},
		{3, &k.Low},
		{4, &k.Close},
		{5, &k.Volume},
		{6, &k.CloseTime},
		{7, &k.QuoteAssetVolume},
		{8, &k.TradeCount},
		{9, &k.TakerBuyBaseVolume},
		{10, &k.TakerBuyQuoteVolume},
	}
	for _, f := range fields {
		if err := json.Unmarshal(raw[f.index], f.dest); err != nil {
			return err
		}
	}
	return nil
}

// TestKlineUnmarshalJSON_MatchesReference 는 정상/경계/오류 입력에서 Kline.UnmarshalJSON 이
// 기존 필드별 디코딩과 결과 값, 오류, 오류 시 부분 갱신까지 같은지 확인합니다.
func TestKlineUnmarshalJSON_MatchesReference(t *testing.T) {
	valid11 := `[1499040000000,"0.01634790","0.80000000","0.01575800","0.01577100","148976.11427815",1499644799999,"2434.19055334",308,"1756.87402397","28.46694368"]`
	valid12 := valid11[:len(valid11)-1] + `,"0"]`

	base := []string{
		`1499040000000`, `"0.01634790"`, `"0.80000000"`, `"0.01575800"`, `"0.01577100"`,
		`"148976.11427815"`, `1499644799999`, `"2434.19055334"`, `308`, `"1756.87402397"`, `"28.46694368"`,
	}
	with := func(pos int, token string) string {
		fields := append([]string(nil), base...)
		fields[pos] = token
		return "[" + strings.Join(fields, ",") + "]"
	}
	with12 := func(token string) string {
		return valid11[:len(valid11)-1] + "," + token + "]"
	}

	var cases []struct {
		name string
		data string
	}
	add := func(name, data string) {
		cases = append(cases, struct {
			name string
			data string
		}{name, data})
	}

	add("valid 11 elems", valid11)
	add("valid 12 elems", valid12)
	add("valid 13 elems", valid12[:len(valid12)-1]+`,"0","extra"]`)
	add("whitespace around values", `[ 1499040000000 , "0.01634790" , "0.80000000" , "0.01575800" , "0.01577100" , "148976.11427815" , 1499644799999 , "2434.19055334" , 308 , "1756.87402397" , "28.46694368" , "0" ]`)
	add("newline whitespace", "[\n1499040000000,\t\"0.01634790\",\n\"0.80000000\",\"0.01575800\",\"0.01577100\",\"148976.11427815\",1499644799999,\"2434.19055334\",308,\"1756.87402397\",\"28.46694368\"\n]")
	add("empty row", `[]`)
	add("whitespace empty row", `[  ]`)
	add("short row 1 elem", `[1499040000000]`)
	add("short row 10 elems", `[1499040000000,"0.1","0.2","0.3","0.4","0.5",1499644799999,"0.6",308,"0.7"]`)
	add("row is null", `[null]`)
	add("row is object", `[{"a":1}]`)
	add("row is number", `[123]`)
	add("row is string", `["x"]`)
	add("row is nested array", `[[]]`)
	add("top-level null", `null`)
	add("top-level object", `{}`)
	add("top-level number", `123`)
	add("top-level string", `"x"`)
	add("all null fields", `[null,null,null,null,null,null,null,null,null,null,null]`)
	add("wrong type int->string pos0", with(0, `"x"`))
	add("wrong type string->int pos0", with(0, `"1499040000000"`))
	add("wrong type number->string pos1", with(1, `123`))
	add("wrong type string->int pos6", with(6, `"1499644799999"`))
	add("wrong type bool->int pos8", with(8, `true`))
	add("fraction into int pos0", with(0, `1499040000000.5`))
	add("exponent into int pos0", with(0, `1e3`))
	add("fraction into int pos8", with(8, `308.5`))
	add("escaped string field", with(1, `"a\u0062c"`))
	add("escaped quote and slash", with(1, `"a\"b\\c"`))
	add("unicode literal field", with(1, `"가격"`))
	add("unicode escape field", with(1, `"\uac00\uaca9"`))
	add("surrogate pair field", with(1, `"\ud83d\ude00"`))
	add("lone surrogate field", with(1, `"\ud800"`))
	add("invalid utf8 field", with(1, "\"\xff\""))
	add("control escape field", with(1, `"a\nb\tc"`))
	add("raw tab in string", with(1, "\"a\tb\""))
	add("empty string field", with(1, `""`))
	add("min int64", with(0, `-9223372036854775808`))
	add("max int64", with(0, `9223372036854775807`))
	add("int64 overflow", with(0, `9223372036854775808`))
	add("int64 underflow", with(0, `-9223372036854775809`))
	add("negative zero", with(0, `-0`))
	add("leading zero number", with(0, `01`))
	add("plus sign number", with(0, `+1`))
	add("malformed trailing comma", `[1499040000000,]`)
	add("malformed truncated", `[1499040000000`)
	add("malformed bad number", `[abc]`)
	add("malformed trailing garbage", valid11+`x`)
	add("malformed missing comma", `[1499040000000 "0.1"]`)
	add("malformed empty input", ``)
	for _, token := range []string{`"0"`, `0`, `1.5`, `1e3`, `null`, `true`, `false`, `{}`, `[]`, `"a\u0062"`} {
		add("12th element "+token, with12(token))
	}
	for pos := range base {
		add(fmt.Sprintf("null field pos %d", pos), with(pos, `null`))
	}

	pre := Kline{
		Symbol: "BTCUSDT", Interval: Interval1m,
		OpenTime: 111, Open: "o", High: "h", Low: "l", Close: "c", Volume: "v",
		CloseTime: 222, QuoteAssetVolume: "q", TradeCount: 333,
		TakerBuyBaseVolume: "bb", TakerBuyQuoteVolume: "bq",
	}
	for _, tc := range cases {
		for _, receiver := range []struct {
			name string
			pre  Kline
		}{{"zero", Kline{}}, {"prefilled", pre}} {
			t.Run(tc.name+"/"+receiver.name, func(t *testing.T) {
				got := receiver.pre
				gotErr := got.UnmarshalJSON([]byte(tc.data))

				want := receiver.pre
				wantErr := unmarshalKlineReferenceInto(&want, []byte(tc.data))

				if (gotErr == nil) != (wantErr == nil) {
					t.Fatalf("err = %v, want %v", gotErr, wantErr)
				}
				if gotErr != nil && gotErr.Error() != wantErr.Error() {
					t.Fatalf("err = %q, want %q", gotErr, wantErr)
				}
				if got != want {
					t.Fatalf("kline = %+v\nwant %+v", got, want)
				}
			})
		}
	}
}

// TestListCandles_RejectsNullCandleAndShortRows 는 null 캔들과 짧은 행이 계속 오류인지 확인합니다.
func TestListCandles_RejectsNullCandleAndShortRows(t *testing.T) {
	valid11 := `[1499040000000,"0.01634790","0.80000000","0.01575800","0.01577100","148976.11427815",1499644799999,"2434.19055334",308,"1756.87402397","28.46694368"]`
	cases := []struct {
		name string
		body string
	}{
		{"null candle", `[null]`},
		{"null candle after valid", `[` + valid11 + `,null]`},
		{"empty row", `[[]]`},
		{"10 element row", `[[1499040000000,"0.1","0.2","0.3","0.4","0.5",1499644799999,"0.6",308,"0.7"]]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, tc.body), nil
			})
			if _, err := c.ListCandles(context.Background(), &ListCandlesRequest{
				Symbol: "BTCUSDT", Interval: Interval1m,
			}); err == nil {
				t.Fatal("err = nil, want decode error")
			} else if !strings.Contains(err.Error(), "최소 11개") {
				t.Fatalf("err = %v, want minimum element error", err)
			}
		})
	}
}

// TestListCandles_Decodes1000Rows 는 벤치마크와 같은 1000행 응답이 모두 디코딩되는지 확인합니다.
func TestListCandles_Decodes1000Rows(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, kline1000Body()), nil
	})
	candles, err := c.ListCandles(context.Background(), &ListCandlesRequest{
		Symbol: "BTCUSDT", Interval: Interval1m, Limit: 1000,
	})
	if err != nil {
		t.Fatalf("ListCandles: %v", err)
	}
	if len(candles) != 1000 {
		t.Fatalf("len = %d, want 1000", len(candles))
	}
	first, last := candles[0], candles[999]
	if first.Symbol != "BTCUSDT" || first.Interval != Interval1m ||
		first.OpenTime != 1499040000000 || first.Close != "0.01577100" || first.TradeCount != 308 {
		t.Fatalf("first = %+v", first)
	}
	if last.OpenTime != 1499040000000+999*60000 || last.CloseTime != last.OpenTime+59999 {
		t.Fatalf("last = %+v", last)
	}
}
