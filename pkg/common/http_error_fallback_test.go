package common_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/common"
	"github.com/goccy/go-json"
)

func TestHTTPError_MatchedNilDecoderOn2xxFallbackReturnsStatusOnly(t *testing.T) {
	// Given
	decoderCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"count":"bad"}`)
	}))
	defer srv.Close()
	client := common.NewClient(srv.URL, "", "", "", nil, func(io.Reader, int) (bool, error) {
		decoderCalled = true
		return true, nil
	})
	var out struct {
		Count int `json:"count"`
	}

	// When
	err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/resource", nil, &out)

	// Then
	if !decoderCalled {
		t.Fatal("expected fallback ErrorDecoder to be called")
	}
	if err == nil {
		t.Fatal("expected 2xx fallback status error, got nil")
	}
	var httpErr common.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
	}
	if httpErr.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, http.StatusOK)
	}
	if httpErr.Err != nil {
		t.Fatalf("Err = %v, want nil", httpErr.Err)
	}
	if err.Error() != "API 요청 실패 (상태 코드 200)" {
		t.Fatalf("error text = %q, want status-only text", err.Error())
	}
}

func TestHTTPError_2xxParseFailureWrapsParseError(t *testing.T) {
	// Given
	const body = `{"count":"bad"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	client := common.NewClient(srv.URL, "", "", "", nil, nil)
	var out struct {
		Count int `json:"count"`
	}
	var wantOut struct {
		Count int `json:"count"`
	}
	wantParseErr := json.NewDecoder(strings.NewReader(body)).Decode(&wantOut)
	if wantParseErr == nil {
		t.Fatal("test fixture must fail JSON decoding")
	}

	// When
	err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/resource", nil, &out)

	// Then
	if err == nil {
		t.Fatal("expected JSON parse error")
	}
	var httpErr common.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
	}
	if httpErr.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, http.StatusOK)
	}
	if httpErr.Err == nil {
		t.Fatal("HTTPError.Err = nil, want parse error")
	}
	if errors.Unwrap(err) == nil {
		t.Fatal("errors.Unwrap(err) = nil, want parse error")
	}
	wantText := fmt.Sprintf("JSON 파싱 실패: %v", wantParseErr)
	if err.Error() != wantText {
		t.Fatalf("error text = %q, want %q", err.Error(), wantText)
	}
	if httpErr.Err.Error() != wantParseErr.Error() {
		t.Fatalf("wrapped parse error = %q, want %q", httpErr.Err.Error(), wantParseErr.Error())
	}
}

func TestHTTPError_2xxFallbackMatchedExchangeErrorPreservesTextAndCause(t *testing.T) {
	// Given
	decoderCalled := false
	wantExchange := binance.ErrorResponse{Code: -2011, Msg: "Unknown order sent."}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"ok":true,"count":"bad"}`)
	}))
	defer srv.Close()
	client := common.NewClient(srv.URL, "", "", "", nil, func(io.Reader, int) (bool, error) {
		decoderCalled = true
		return true, wantExchange
	})
	var out struct {
		Count int `json:"count"`
	}

	// When
	err := client.DoQuery(context.Background(), http.MethodGet, false, "/v1/resource", nil, &out)

	// Then
	if !decoderCalled {
		t.Fatal("expected fallback ErrorDecoder to be called")
	}
	if err == nil {
		t.Fatal("expected fallback exchange error")
	}
	var httpErr common.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error type = %T, want common.HTTPError: %v", err, err)
	}
	if httpErr.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want %d", httpErr.StatusCode, http.StatusOK)
	}
	if httpErr.Err == nil {
		t.Fatal("HTTPError.Err = nil, want exchange error")
	}
	var exchangeErr binance.ErrorResponse
	if !errors.As(err, &exchangeErr) || exchangeErr != wantExchange {
		t.Fatalf("exchange error = %+v, want %+v", exchangeErr, wantExchange)
	}
	if !errors.Is(err, wantExchange) {
		t.Fatalf("errors.Is(%v, %+v) = false", err, wantExchange)
	}
	if unwrapped := errors.Unwrap(err); unwrapped == nil || unwrapped.Error() != wantExchange.Error() {
		t.Fatalf("wrapped error = %v, want %v", unwrapped, wantExchange)
	}
	if err.Error() != wantExchange.Error() {
		t.Fatalf("error text = %q, want %q", err.Error(), wantExchange.Error())
	}
}

func TestHTTPError_ManualConstructionFallback(t *testing.T) {
	exchangeErr := binance.ErrorResponse{Code: -2011, Msg: "Unknown order sent."}
	cases := []struct {
		name     string
		err      common.HTTPError
		wantText string
		wantErr  error
	}{
		{
			name:     "nil cause renders status only",
			err:      common.HTTPError{StatusCode: http.StatusBadGateway},
			wantText: "API 요청 실패 (상태 코드 502)",
		},
		{
			name:     "4xx cause renders cause text",
			err:      common.HTTPError{StatusCode: http.StatusConflict, Err: exchangeErr},
			wantText: exchangeErr.Error(),
			wantErr:  exchangeErr,
		},
		{
			name:     "5xx cause renders status prefix",
			err:      common.HTTPError{StatusCode: http.StatusServiceUnavailable, Err: exchangeErr},
			wantText: "API 요청 실패 (상태 코드 503): " + exchangeErr.Error(),
			wantErr:  exchangeErr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.wantText {
				t.Fatalf("Error() = %q, want %q", got, tc.wantText)
			}
			if tc.wantErr == nil {
				if errors.Unwrap(tc.err) != nil {
					t.Fatalf("Unwrap() = %v, want nil", errors.Unwrap(tc.err))
				}
				return
			}
			if errors.Unwrap(tc.err) == nil {
				t.Fatal("Unwrap() = nil, want wrapped error")
			}
			if !errors.Is(tc.err, tc.wantErr) {
				t.Fatalf("errors.Is(%v, %v) = false", tc.err, tc.wantErr)
			}
		})
	}
}
