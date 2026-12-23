package common_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/common"
)

func TestHTTPError_UnmatchedNon2xxReturnsHTTPError(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		decoder  common.ErrorDecoder
		wantCode int
		wantText string
	}{
		{
			name:     "502 html body with unmatched decoder",
			status:   http.StatusBadGateway,
			body:     "<html>502 Bad Gateway</html>",
			decoder:  func(io.Reader, int) (bool, error) { return false, nil },
			wantCode: http.StatusBadGateway,
			wantText: "API 요청 실패 (상태 코드 502)",
		},
		{
			name:     "502 empty body with unmatched decoder",
			status:   http.StatusBadGateway,
			body:     "",
			decoder:  func(io.Reader, int) (bool, error) { return false, nil },
			wantCode: http.StatusBadGateway,
			wantText: "API 요청 실패 (상태 코드 502)",
		},
		{
			name:     "400 unmatched decoder",
			status:   http.StatusBadRequest,
			body:     `{"message":"not business error"}`,
			decoder:  func(io.Reader, int) (bool, error) { return false, nil },
			wantCode: http.StatusBadRequest,
			wantText: "API 요청 실패 (상태 코드 400)",
		},
		{
			name:     "500 without decoder",
			status:   http.StatusInternalServerError,
			body:     "unread",
			decoder:  nil,
			wantCode: http.StatusInternalServerError,
			wantText: "API 요청 실패 (상태 코드 500)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			client := common.NewClient(srv.URL, "", "", "", nil, tc.decoder)
			var out map[string]any

			// When
			err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/resource", nil, &out)

			// Then
			if err == nil {
				t.Fatal("expected non-2xx status error")
			}
			var httpErr common.HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
			}
			if httpErr.StatusCode != tc.wantCode {
				t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, tc.wantCode)
			}
			if httpErr.Err != nil {
				t.Fatalf("Err = %v, want nil", httpErr.Err)
			}
			if err.Error() != tc.wantText {
				t.Fatalf("error text = %q, want %q", err.Error(), tc.wantText)
			}
			if errors.Unwrap(err) != nil {
				t.Fatalf("unexpected wrapped error: %v", errors.Unwrap(err))
			}
		})
	}
}

func TestHTTPError_MatchedDecoderWithNilErrorReturnsStatusOnly(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		wantCode int
		wantText string
	}{
		{
			name:     "503 matched nil decoder error",
			status:   http.StatusServiceUnavailable,
			wantCode: http.StatusServiceUnavailable,
			wantText: "API 요청 실패 (상태 코드 503)",
		},
		{
			name:     "400 matched nil decoder error",
			status:   http.StatusBadRequest,
			wantCode: http.StatusBadRequest,
			wantText: "API 요청 실패 (상태 코드 400)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			decoderCalled := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, "gateway response")
			}))
			defer srv.Close()
			client := common.NewClient(srv.URL, "", "", "", nil, func(r io.Reader, status int) (bool, error) {
				decoderCalled = true
				if status != tc.status {
					t.Fatalf("decoder status = %d, want %d", status, tc.status)
				}
				return true, nil
			})
			var out map[string]any

			// When
			err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/resource", nil, &out)

			// Then
			if !decoderCalled {
				t.Fatal("expected ErrorDecoder to be called")
			}
			if err == nil {
				t.Fatal("expected non-2xx status error, got nil")
			}
			if strings.Contains(err.Error(), "%!w(<nil>)") {
				t.Fatalf("error text contains %%!w(<nil>): %q", err.Error())
			}
			var httpErr common.HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
			}
			if httpErr.StatusCode != tc.wantCode {
				t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, tc.wantCode)
			}
			if httpErr.Err != nil {
				t.Fatalf("Err = %v, want nil", httpErr.Err)
			}
			if err.Error() != tc.wantText {
				t.Fatalf("error text = %q, want %q", err.Error(), tc.wantText)
			}
			if errors.Unwrap(err) != nil {
				t.Fatalf("unexpected wrapped error: %v", errors.Unwrap(err))
			}
		})
	}
}

func TestHTTPError_MatchedExchangeErrorPreservesTextAndCause(t *testing.T) {
	cases := []struct {
		name         string
		status       int
		body         string
		wantExchange binance.ErrorResponse
		wantText     string
	}{
		{
			name:         "409 matched exchange error keeps exchange text",
			status:       http.StatusConflict,
			body:         `{"code":-2011,"msg":"Unknown order sent."}`,
			wantExchange: binance.ErrorResponse{Code: -2011, Msg: "Unknown order sent."},
			wantText:     "API 에러: Unknown order sent. (코드: -2011)",
		},
		{
			name:         "503 matched exchange error keeps status prefix",
			status:       http.StatusServiceUnavailable,
			body:         `{"code":-1000,"msg":"internal error"}`,
			wantExchange: binance.ErrorResponse{Code: -1000, Msg: "internal error"},
			wantText:     "API 요청 실패 (상태 코드 503): API 에러: internal error (코드: -1000)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			client := binance.NewClient("", "", binance.WithBaseURL(srv.URL))

			// When
			_, err := client.SyncTime(context.Background())

			// Then
			if err == nil {
				t.Fatal("expected non-2xx status error")
			}
			var httpErr common.HTTPError
			if !errors.As(err, &httpErr) {
				t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
			}
			if httpErr.StatusCode != tc.status {
				t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, tc.status)
			}
			if httpErr.Err == nil {
				t.Fatal("HTTPError.Err = nil, want exchange error")
			}
			var exchangeErr binance.ErrorResponse
			if !errors.As(err, &exchangeErr) {
				t.Fatalf("error type = %T, want binance.ErrorResponse: %v", err, err)
			}
			if exchangeErr != tc.wantExchange {
				t.Fatalf("exchange error = %+v, want %+v", exchangeErr, tc.wantExchange)
			}
			if !errors.Is(err, tc.wantExchange) || !errors.Is(httpErr.Err, tc.wantExchange) {
				t.Fatalf("exchange error not reachable: err=%v HTTPError.Err=%v", err, httpErr.Err)
			}
			if errors.Unwrap(err) == nil {
				t.Fatal("errors.Unwrap(err) = nil, want wrapped exchange error")
			}
			if err.Error() != tc.wantText || httpErr.Error() != tc.wantText {
				t.Fatalf("error text = %q / %q, want %q", err.Error(), httpErr.Error(), tc.wantText)
			}
		})
	}
}
