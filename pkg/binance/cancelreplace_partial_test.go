package binance_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func newCancelReplaceServer(t *testing.T, status int, body string) *binance.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v3/order/cancelReplace" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return binance.NewClient("test-api-key", "test-secret-key", binance.WithBaseURL(server.URL))
}

func cancelReplaceRequest() *binance.CancelReplaceRequest {
	return &binance.CancelReplaceRequest{
		Symbol:            "BTCUSDT",
		Side:              binance.SideBuy,
		Type:              binance.OrderTypeLimit,
		TimeInForce:       binance.TimeInForceGTC,
		Quantity:          "0.01",
		Price:             "50000",
		CancelReplaceMode: "STOP_ON_FAILURE",
		CancelOrderID:     1001,
	}
}

func forEachErrorStatus(t *testing.T, fn func(t *testing.T, status int)) {
	t.Helper()

	for _, status := range []int{http.StatusBadRequest, http.StatusConflict} {
		t.Run(http.StatusText(status), func(t *testing.T) { fn(t, status) })
	}
}

func requireCancelReplaceError(t *testing.T, res *binance.CancelReplaceResponse, err error) binance.CancelReplaceError {
	t.Helper()

	if err == nil {
		t.Fatal("error expected for partial failure response")
	}
	if res != nil {
		t.Fatalf("response = %+v, want nil", res)
	}
	var replaceErr binance.CancelReplaceError
	if !errors.As(err, &replaceErr) {
		t.Fatalf("err type = %T, want CancelReplaceError (err=%v)", err, err)
	}
	var apiErr binance.ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("err does not unwrap to binance.ErrorResponse (err=%v)", err)
	}
	if apiErr.Code != replaceErr.Code || apiErr.Msg != replaceErr.Msg {
		t.Fatalf("unwrapped ErrorResponse = %+v, want Code/Msg %d/%q", apiErr, replaceErr.Code, replaceErr.Msg)
	}
	if !binance.IsCode(err, replaceErr.Code) {
		t.Fatalf("IsCode(%d) = false, want true", replaceErr.Code)
	}
	return replaceErr
}

func requireContains(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("Error() = %q, want it to contain %q", text, want)
		}
	}
}

// TestCancelAndNewOrder_NestedPartialFailure_CancelSuccessNewOrderFailure 는
// Binance 가 `data` 아래에 단계별 결과를 중첩해 보내는 부분 실패 응답(HTTP 400/409)을
// 호출자가 CancelReplaceError 로 받고 어느 단계가 성공/실패했는지 꺼낼 수 있는지 확인합니다.
// 실패한 단계가 주문 모양({"status":"REJECTED"})이면 NewOrderResponse 로 디코딩되고
// NewOrderError 는 nil 로 남는지도 함께 확인합니다.
func TestCancelAndNewOrder_NestedPartialFailure_CancelSuccessNewOrderFailure(t *testing.T) {
	const body = `{"code":-2021,"msg":"Order cancel-replace partially failed.","data":{"cancelResult":"SUCCESS","newOrderResult":"FAILURE","cancelResponse":{"symbol":"BTCUSDT","orderId":1001,"clientOrderId":"cancel-client-1","origClientOrderId":"orig-client-1","status":"CANCELED"},"newOrderResponse":{"symbol":"BTCUSDT","clientOrderId":"new-client-1","status":"REJECTED"}}}`

	forEachErrorStatus(t, func(t *testing.T, status int) {
		client := newCancelReplaceServer(t, status, body)
		res, err := client.CancelAndNewOrder(context.Background(), cancelReplaceRequest())
		replaceErr := requireCancelReplaceError(t, res, err)

		if replaceErr.Code != -2021 || replaceErr.Msg != "Order cancel-replace partially failed." {
			t.Errorf("Code/Msg = %d/%q, want -2021/partial failure message", replaceErr.Code, replaceErr.Msg)
		}
		if replaceErr.CancelResult != "SUCCESS" || replaceErr.NewOrderResult != "FAILURE" {
			t.Errorf("results = %q/%q, want SUCCESS/FAILURE", replaceErr.CancelResult, replaceErr.NewOrderResult)
		}
		gotCancel := replaceErr.CancelResponse
		if gotCancel == nil || gotCancel.Symbol != "BTCUSDT" || gotCancel.OrderID != 1001 ||
			gotCancel.ClientOrderID != "cancel-client-1" || gotCancel.OrigClientOrderID != "orig-client-1" ||
			gotCancel.Status != "CANCELED" {
			t.Errorf("CancelResponse = %+v, want decoded cancel order", gotCancel)
		}
		gotNew := replaceErr.NewOrderResponse
		if gotNew == nil || gotNew.Symbol != "BTCUSDT" || gotNew.ClientOrderID != "new-client-1" ||
			gotNew.Status != "REJECTED" {
			t.Errorf("NewOrderResponse = %+v, want decoded new order response", gotNew)
		}
		if replaceErr.CancelError != nil || replaceErr.NewOrderError != nil {
			t.Errorf("stage errors = %+v/%+v, want nil/nil for order-shaped responses", replaceErr.CancelError, replaceErr.NewOrderError)
		}
		requireContains(t, err.Error(), "cancel=SUCCESS newOrder=FAILURE", "-2021")
	})
}

// TestCancelAndNewOrder_NestedPartialFailure_NewOrderAccepted 는 취소는 실패했지만
// 새 주문이 이미 접수된 부분 실패 응답에서 NewOrderResult=SUCCESS 와 NewOrderResponse 가
// 보존되는지 확인합니다.
//
// HTTP 400/409 는 여전히 오류 응답이므로 CancelAndNewOrder 는 error 를 반환합니다.
// 호출자는 재시도하기 전에 NewOrderResult/NewOrderResponse 를 확인해 이미 접수된
// 주문을 중복 전송하지 않아야 합니다.
func TestCancelAndNewOrder_NestedPartialFailure_NewOrderAccepted(t *testing.T) {
	const body = `{"code":-2021,"msg":"Order cancel-replace partially failed.","data":{"cancelResult":"FAILURE","newOrderResult":"SUCCESS","cancelResponse":null,"newOrderResponse":{"symbol":"BTCUSDT","orderId":2002,"clientOrderId":"new-client-2","transactTime":1700000000000,"status":"NEW"}}}`

	forEachErrorStatus(t, func(t *testing.T, status int) {
		client := newCancelReplaceServer(t, status, body)
		res, err := client.CancelAndNewOrder(context.Background(), cancelReplaceRequest())
		replaceErr := requireCancelReplaceError(t, res, err)

		if replaceErr.CancelResult != "FAILURE" || replaceErr.NewOrderResult != "SUCCESS" {
			t.Fatalf("results = %q/%q, want FAILURE/SUCCESS", replaceErr.CancelResult, replaceErr.NewOrderResult)
		}
		gotNew := replaceErr.NewOrderResponse
		if gotNew == nil || gotNew.OrderID != 2002 || gotNew.Symbol != "BTCUSDT" ||
			gotNew.ClientOrderID != "new-client-2" || gotNew.Status != "NEW" ||
			gotNew.TransactTime != 1700000000000 {
			t.Errorf("NewOrderResponse = %+v, want accepted new order details", gotNew)
		}
		if replaceErr.CancelError != nil || replaceErr.NewOrderError != nil {
			t.Errorf("stage errors = %+v/%+v, want nil/nil", replaceErr.CancelError, replaceErr.NewOrderError)
		}
		requireContains(t, err.Error(), "cancel=FAILURE newOrder=SUCCESS", "-2021")
	})
}

// TestCancelAndNewOrder_TopLevelFallback 은 기존 최상위 형식의 부분 실패 응답도
// 계속 CancelReplaceError 로 매칭되는지 확인합니다.
func TestCancelAndNewOrder_TopLevelFallback(t *testing.T) {
	const body = `{"code":-2011,"msg":"Unknown order sent.","cancelResult":"FAILURE","newOrderResult":"NOT_ATTEMPTED","cancelResponse":null,"newOrderResponse":null}`

	forEachErrorStatus(t, func(t *testing.T, status int) {
		client := newCancelReplaceServer(t, status, body)
		res, err := client.CancelAndNewOrder(context.Background(), cancelReplaceRequest())
		replaceErr := requireCancelReplaceError(t, res, err)

		if replaceErr.Code != -2011 || replaceErr.Msg != "Unknown order sent." {
			t.Errorf("Code/Msg = %d/%q, want -2011/Unknown order sent.", replaceErr.Code, replaceErr.Msg)
		}
		if replaceErr.CancelResult != "FAILURE" || replaceErr.NewOrderResult != "NOT_ATTEMPTED" {
			t.Errorf("results = %q/%q, want FAILURE/NOT_ATTEMPTED", replaceErr.CancelResult, replaceErr.NewOrderResult)
		}
		if replaceErr.CancelResponse != nil || replaceErr.NewOrderResponse != nil {
			t.Errorf("responses = %+v/%+v, want nil/nil", replaceErr.CancelResponse, replaceErr.NewOrderResponse)
		}
		if replaceErr.CancelError != nil || replaceErr.NewOrderError != nil {
			t.Errorf("stage errors = %+v/%+v, want nil/nil", replaceErr.CancelError, replaceErr.NewOrderError)
		}
		requireContains(t, err.Error(), "cancel=FAILURE newOrder=NOT_ATTEMPTED", "-2011")
	})
}

// TestCancelAndNewOrder_NonCancelReplaceError 는 cancelReplace 결과가 없는 응답이
// CancelReplaceError 로 잘못 매칭되지 않고 기존 오류 처리(ErrorResponse 또는 상태 코드 오류)를
// 유지하는지 확인합니다.
func TestCancelAndNewOrder_NonCancelReplaceError(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantAPIErr bool
		wantCode   int
		wantMsg    string
	}{
		{name: "standard error", body: `{"code":-1121,"msg":"Invalid symbol."}`, wantAPIErr: true, wantCode: -1121, wantMsg: "Invalid symbol."},
		{name: "nested data without results", body: `{"code":-1000,"msg":"An unknown error occured.","data":{}}`, wantAPIErr: true, wantCode: -1000, wantMsg: "An unknown error occured."},
		{name: "nested data with empty results", body: `{"code":-1000,"msg":"An unknown error occured.","data":{"cancelResult":"","newOrderResult":""}}`, wantAPIErr: true, wantCode: -1000, wantMsg: "An unknown error occured."},
		{name: "empty object", body: `{}`},
		{name: "empty body", body: ``},
		{name: "non json", body: `<html>502 Bad Gateway</html>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newCancelReplaceServer(t, http.StatusBadRequest, tt.body)
			res, err := client.CancelAndNewOrder(context.Background(), cancelReplaceRequest())
			if err == nil {
				t.Fatal("error expected for 400 response")
			}
			if res != nil {
				t.Fatalf("response = %+v, want nil", res)
			}

			var replaceErr binance.CancelReplaceError
			if errors.As(err, &replaceErr) {
				t.Fatalf("err matched CancelReplaceError unexpectedly: %+v", replaceErr)
			}

			var apiErr binance.ErrorResponse
			gotAPIErr := errors.As(err, &apiErr)
			if gotAPIErr != tt.wantAPIErr {
				t.Fatalf("errors.As(ErrorResponse) = %v, want %v (err=%v)", gotAPIErr, tt.wantAPIErr, err)
			}
			if tt.wantAPIErr {
				if apiErr.Code != tt.wantCode || apiErr.Msg != tt.wantMsg {
					t.Errorf("ErrorResponse = %+v, want code=%d msg=%q", apiErr, tt.wantCode, tt.wantMsg)
				}
				return
			}
			if !strings.Contains(err.Error(), "400") {
				t.Errorf("Error() = %q, want status code 400", err.Error())
			}
		})
	}
}
