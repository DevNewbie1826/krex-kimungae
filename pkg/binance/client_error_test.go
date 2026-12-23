package binance

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/DevNewbie1826/krex/pkg/common"
)

func TestDecodeError_BinanceFormats(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		matched bool
		code    int
		msg     string
	}{
		{"standard", `{"code":-1121,"msg":"Invalid symbol."}`, true, -1121, "Invalid symbol."},
		{"timestamp outside recvWindow", `{"code":-1021,"msg":"Timestamp for this request is outside of the recvWindow."}`, true, -1021, "Timestamp for this request is outside of the recvWindow."},
		{"empty body", ``, false, 0, ""},
		{"non json", `<html>502 Bad Gateway</html>`, false, 0, ""},
		{"null", `null`, false, 0, ""},
		{"empty object", `{}`, false, 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matched, err := decodeError(strings.NewReader(tt.body), http.StatusBadRequest)
			if matched != tt.matched {
				t.Fatalf("matched = %v, want %v (err=%v)", matched, tt.matched, err)
			}
			if !tt.matched {
				if err != nil {
					t.Fatalf("unmatched err = %v, want nil", err)
				}
				return
			}

			apiErr, ok := err.(ErrorResponse)
			if !ok {
				t.Fatalf("err type = %T, want ErrorResponse", err)
			}
			if apiErr.Code != tt.code || apiErr.Msg != tt.msg {
				t.Fatalf("err = %+v, want code=%d msg=%q", apiErr, tt.code, tt.msg)
			}
		})
	}
}

func TestDecodeError_ReaderFailure(t *testing.T) {
	readErr := errors.New("boom")
	matched, err := decodeError(iotest.ErrReader(readErr), http.StatusBadRequest)
	if matched {
		t.Fatalf("matched = true, want false")
	}
	if err == nil {
		t.Fatal("err = nil, want wrapped read failure")
	}
	if !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want wrapping %v", err, readErr)
	}
}

// TestDecodeError_ReaderFailureReachesHTTPError 는 오류 응답 본문을 읽다 실패했을 때
// 원인 오류가 HTTPError.Err 로 보존되고 기존 상태 코드 문구는 유지되는지 확인합니다.
func TestDecodeError_ReaderFailureReachesHTTPError(t *testing.T) {
	// Given
	readErr := errors.New("body read failed")
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		res := newResponse(http.StatusBadGateway, "")
		res.Body = io.NopCloser(iotest.ErrReader(readErr))
		return res, nil
	})

	// When
	_, err := c.ListPrices(context.Background(), &ListTickersRequest{Symbol: "BTCUSDT"})

	// Then
	if err == nil {
		t.Fatal("에러가 반환되어야 합니다")
	}
	if err.Error() != "API 요청 실패 (상태 코드 502)" {
		t.Fatalf("error text = %q, want status-only text", err.Error())
	}
	var httpErr common.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
	}
	if httpErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, http.StatusBadGateway)
	}
	if httpErr.Err == nil {
		t.Fatal("HTTPError.Err = nil, want wrapped read failure")
	}
	if !errors.Is(err, readErr) || !errors.Is(httpErr.Err, readErr) {
		t.Fatalf("read failure cause not reachable: err=%v httpErr.Err=%v", err, httpErr.Err)
	}
}

// TestDecodeError_CancelReplacePartialFailure 는 cancelReplace 의 부분 실패 응답이
// 일반 에러로 뭉개지지 않고 어느 단계가 실패했는지 보존되는지 확인합니다.
func TestDecodeError_CancelReplacePartialFailure(t *testing.T) {
	body := `{"code":-2011,"msg":"Unknown order sent.","cancelResult":"FAILURE","newOrderResult":"NOT_ATTEMPTED","newOrderResponse":null}`

	matched, err := decodeError(strings.NewReader(body), http.StatusBadRequest)
	if !matched {
		t.Fatal("matched = false, want true")
	}

	var replaceErr CancelReplaceError
	if !errors.As(err, &replaceErr) {
		t.Fatalf("err type = %T, want CancelReplaceError", err)
	}
	if replaceErr.CancelResult != "FAILURE" || replaceErr.NewOrderResult != "NOT_ATTEMPTED" {
		t.Fatalf("results = %s/%s, want FAILURE/NOT_ATTEMPTED", replaceErr.CancelResult, replaceErr.NewOrderResult)
	}
	if replaceErr.Code != -2011 {
		t.Fatalf("code = %d, want -2011", replaceErr.Code)
	}
}

// TestIsCode 는 호출 측이 에러 코드로 분기할 수 있는지 확인합니다.
func TestIsCode(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusBadRequest, `{"code":-1121,"msg":"Invalid symbol."}`), nil
	})

	_, err := c.NewOrder(context.Background(), &NewOrderRequest{
		Symbol: "NOPE", Side: SideBuy, Type: OrderTypeMarket, QuoteOrderQty: "10",
	})
	if err == nil {
		t.Fatal("에러가 반환되어야 합니다")
	}
	if !IsCode(err, -1121) {
		t.Fatalf("IsCode(-1121) = false, err = %v", err)
	}
	if IsCode(err, -1021) {
		t.Fatal("IsCode(-1021) = true, want false")
	}
}

// TestNonJSONErrorBody_FallsBackToStatus 는 프록시가 HTML 오류를 반환할 때
// 상태 코드 기반 에러로 처리되는지(패닉 없이) 확인합니다.
func TestNonJSONErrorBody_FallsBackToStatus(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusBadGateway, `<html>502</html>`), nil
	})

	_, err := c.ListPrices(context.Background(), &ListTickersRequest{Symbol: "BTCUSDT"})
	if err == nil {
		t.Fatal("에러가 반환되어야 합니다")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v, 상태 코드가 포함돼야 합니다", err)
	}
}
