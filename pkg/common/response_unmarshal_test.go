package common_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/DevNewbie1826/krex/pkg/upbit"
	"github.com/goccy/go-json"
)

type decodeResponseTransport string

func (body decodeResponseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}, nil
}

func TestResponseDecodeMatchesLegacyExchangeResponses(t *testing.T) {
	fixtures := []struct {
		typ reflect.Type
		doc string
	}{
		{reflect.TypeFor[upbit.Ticker](), `{"market":"KRW-BTC","trade_price":125.5,"timestamp":1794364976000}`},
		{reflect.TypeFor[upbit.Order](), `{"market":"KRW-BTC","uuid":"order-1","trades_count":1,"trades":[{"market":"KRW-BTC","price":"125.5"}]}`},
		{reflect.TypeFor[upbit.Orderbook](), `{"market":"KRW-BTC","timestamp":1794364976000,"orderbook_units":[{"ask_price":125.5,"bid_size":2}]}`},
		{reflect.TypeFor[bithumb.Ticker](), `{"market":"KRW-BTC","trade_price":125,"timestamp":1794364976000}`},
		{reflect.TypeFor[bithumb.Order](), `{"market":"KRW-BTC","uuid":"order-1","price":"125.5","trades_count":1}`},
		{reflect.TypeFor[bithumb.Account](), `{"currency":"BTC","balance":"1.5","avg_buy_price_modified":true}`},
	}
	for _, fixture := range fixtures {
		keyEnd := strings.IndexByte(fixture.doc[2:], '"') + 2
		valueStart := keyEnd + 2
		valueEnd := strings.IndexByte(fixture.doc, ',')
		key := fixture.doc[2:keyEnd]
		mutations := []struct{ name, doc string }{
			{"as_is", fixture.doc},
			{"whitespace", " \r\n\t" + fixture.doc + "\n "},
			{"unknown_field", `{"unknown":{"nested":[1,null,"x"]},` + fixture.doc[1:]},
			{"null_field", fixture.doc[:valueStart] + "null" + fixture.doc[valueEnd:]},
			{"null_target", "null"},
			{"upper_key", strings.Replace(fixture.doc, key, strings.ToUpper(key), 1)},
			{"title_key", strings.Replace(fixture.doc, key, strings.ToUpper(key[:1])+key[1:], 1)},
			{"duplicate_key", fixture.doc[:valueStart] + `"first",` + fixture.doc[1:]},
			{"trailing_value", fixture.doc + ` {"extra":1}`},
			{"trailing_garbage", fixture.doc + " !!!"},
			{"truncated", fixture.doc[:len(fixture.doc)-2]},
			{"type_mismatch", fixture.doc[:valueStart] + `{"unexpected":"object"}` + fixture.doc[valueEnd:]},
			{"partial_type_mismatch", fixture.doc[:valueEnd] + `,"` + key + `":123}`},
			{"empty", ""},
			{"whitespace_only", " \r\n\t"},
		}
		for _, array := range []bool{false, true} {
			typ := fixture.typ
			if array {
				typ = reflect.SliceOf(typ)
			}
			for _, seeded := range []bool{false, true} {
				for _, debug := range []bool{false, true} {
					for _, mutation := range mutations {
						name := fmt.Sprintf("%s/array=%t/seeded=%t/debug=%t/%s", fixture.typ, array, seeded, debug, mutation.name)
						t.Run(name, func(t *testing.T) {
							// Given identical empty or previously populated exchange results.
							doc, seed := mutation.doc, fixture.doc
							if array {
								seed = "[" + seed + "]"
								switch mutation.name {
								case "trailing_value", "trailing_garbage":
									doc = "[" + fixture.doc + "]" + strings.TrimPrefix(doc, fixture.doc)
								case "empty", "whitespace_only", "null_target":
								default:
									doc = "[" + doc + "]"
								}
							}
							want, got := reflect.New(typ).Interface(), reflect.New(typ).Interface()
							if seeded {
								for _, target := range []any{want, got} {
									if err := json.Unmarshal([]byte(seed), target); err != nil {
										t.Fatal(err)
									}
								}
							}
							wantErr := json.NewDecoder(strings.NewReader(doc)).Decode(want)
							if errors.Is(wantErr, io.EOF) {
								wantErr = nil
							} else if wantErr != nil {
								wantErr = fmt.Errorf("JSON 파싱 실패: %w", wantErr)
							}
							var log bytes.Buffer
							client := common.NewClient("https://api.test", "", "", "", nil, nil)
							if debug {
								common.WithDebug(&log)(client)
							}
							client.HttpClient = &http.Client{Transport: decodeResponseTransport(doc)}

							// When the production response path decodes the mutated body.
							gotErr := client.DoQuery(context.Background(), http.MethodGet, false, "/response", nil, got)

							// Then values, partial failure state, and error text match Decoder.
							if (gotErr == nil) != (wantErr == nil) || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
								t.Errorf("error = %v; Decoder = %v", gotErr, wantErr)
							}
							if !reflect.DeepEqual(got, want) {
								t.Errorf("result = %#v; Decoder = %#v; body = %q", got, want, doc)
							}
						})
					}
				}
			}
		}
	}
}
