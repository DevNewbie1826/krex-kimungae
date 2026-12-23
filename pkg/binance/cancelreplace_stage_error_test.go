package binance_test

import (
	"context"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
)

func assertStageError(t *testing.T, name string, got, want *binance.ErrorResponse) {
	t.Helper()

	if want == nil {
		if got != nil {
			t.Errorf("%s = %+v, want nil", name, got)
		}
		return
	}
	if got == nil || got.Code != want.Code || got.Msg != want.Msg {
		t.Errorf("%s = %+v, want %+v", name, got, want)
	}
}

// TestCancelAndNewOrder_NestedPartialFailure_StageErrorResponses 는 Binance 문서의
// 부분 실패 응답처럼 실패한 단계의 응답이 {"code":...,"msg":...} 오류 객체일 때
// 주문 응답 포인터는 nil 로 두고 단계별 오류 필드에 code/msg 를 보존하는지 확인합니다.
func TestCancelAndNewOrder_NestedPartialFailure_StageErrorResponses(t *testing.T) {
	const (
		newOrderErrorBody = `{"code":-2021,"msg":"Order cancel-replace partially failed.","data":{"cancelResult":"SUCCESS","newOrderResult":"FAILURE","cancelResponse":{"symbol":"BTCUSDT","orderId":1001,"clientOrderId":"cancel-client-1","origClientOrderId":"orig-client-1","status":"CANCELED"},"newOrderResponse":{"code":-2010,"msg":"insufficient balance"}}}`
		cancelErrorBody   = `{"code":-2021,"msg":"Order cancel-replace partially failed.","data":{"cancelResult":"FAILURE","newOrderResult":"SUCCESS","cancelResponse":{"code":-2011,"msg":"Unknown order sent."},"newOrderResponse":{"symbol":"BTCUSDT","orderId":2002,"clientOrderId":"new-client-2","transactTime":1700000000000,"status":"NEW"}}}`
		notAttemptedBody  = `{"code":-2022,"msg":"Order cancel-replace failed.","data":{"cancelResult":"FAILURE","newOrderResult":"NOT_ATTEMPTED","cancelResponse":{"code":-2011,"msg":"Unknown order sent."},"newOrderResponse":null}}`
	)

	tests := []struct {
		name             string
		body             string
		mode             string
		wantCode         int
		wantCancelResult string
		wantNewResult    string
		wantCancelOrder  int64
		wantNewOrder     int64
		wantCancelErr    *binance.ErrorResponse
		wantNewErr       *binance.ErrorResponse
	}{
		{
			name:             "new order failed with error object",
			body:             newOrderErrorBody,
			mode:             "STOP_ON_FAILURE",
			wantCode:         -2021,
			wantCancelResult: "SUCCESS",
			wantNewResult:    "FAILURE",
			wantCancelOrder:  1001,
			wantNewErr:       &binance.ErrorResponse{Code: -2010, Msg: "insufficient balance"},
		},
		{
			name:             "cancel failed with error object, new order accepted",
			body:             cancelErrorBody,
			mode:             "ALLOW_FAILURE",
			wantCode:         -2021,
			wantCancelResult: "FAILURE",
			wantNewResult:    "SUCCESS",
			wantNewOrder:     2002,
			wantCancelErr:    &binance.ErrorResponse{Code: -2011, Msg: "Unknown order sent."},
		},
		{
			name:             "cancel failed with error object, new order not attempted",
			body:             notAttemptedBody,
			mode:             "STOP_ON_FAILURE",
			wantCode:         -2022,
			wantCancelResult: "FAILURE",
			wantNewResult:    "NOT_ATTEMPTED",
			wantCancelErr:    &binance.ErrorResponse{Code: -2011, Msg: "Unknown order sent."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			forEachErrorStatus(t, func(t *testing.T, status int) {
				client := newCancelReplaceServer(t, status, tt.body)
				req := cancelReplaceRequest()
				req.CancelReplaceMode = tt.mode
				res, err := client.CancelAndNewOrder(context.Background(), req)
				replaceErr := requireCancelReplaceError(t, res, err)

				if replaceErr.Code != tt.wantCode {
					t.Errorf("Code = %d, want %d", replaceErr.Code, tt.wantCode)
				}
				if replaceErr.CancelResult != tt.wantCancelResult || replaceErr.NewOrderResult != tt.wantNewResult {
					t.Fatalf("results = %q/%q, want %s/%s",
						replaceErr.CancelResult, replaceErr.NewOrderResult, tt.wantCancelResult, tt.wantNewResult)
				}

				if tt.wantCancelOrder == 0 {
					if replaceErr.CancelResponse != nil {
						t.Errorf("CancelResponse = %+v, want nil", replaceErr.CancelResponse)
					}
				} else if replaceErr.CancelResponse == nil || replaceErr.CancelResponse.OrderID != tt.wantCancelOrder {
					t.Errorf("CancelResponse = %+v, want OrderID %d", replaceErr.CancelResponse, tt.wantCancelOrder)
				}
				if tt.wantNewOrder == 0 {
					if replaceErr.NewOrderResponse != nil {
						t.Errorf("NewOrderResponse = %+v, want nil", replaceErr.NewOrderResponse)
					}
				} else if replaceErr.NewOrderResponse == nil || replaceErr.NewOrderResponse.OrderID != tt.wantNewOrder {
					t.Errorf("NewOrderResponse = %+v, want OrderID %d", replaceErr.NewOrderResponse, tt.wantNewOrder)
				}

				assertStageError(t, "CancelError", replaceErr.CancelError, tt.wantCancelErr)
				assertStageError(t, "NewOrderError", replaceErr.NewOrderError, tt.wantNewErr)
				requireContains(t, err.Error(),
					"cancel="+tt.wantCancelResult+" newOrder="+tt.wantNewResult)
			})
		})
	}
}
