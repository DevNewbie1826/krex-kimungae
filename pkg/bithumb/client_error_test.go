package bithumb

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestDecodeError_Variants(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		matched bool
		errName string
		message string
	}{
		{"both", `{"error":{"name":" invalid ","message":" denied "}}`, true, " invalid ", " denied "},
		{"name only", `{"error":{"name":"invalid"}}`, true, "invalid", ""},
		{"message only", `{"error":{"message":"denied"}}`, true, "", "denied"},
		{"blank name", `{"error":{"name":" \t\n","message":"denied"}}`, true, " \t\n", "denied"},
		{"blank message", `{"error":{"name":"invalid","message":" \t\n"}}`, true, "invalid", " \t\n"},
		{"unicode whitespace", `{"error":{"name":"\u2003","message":"\u00a0"}}`, true, "\u2003", "\u00a0"},
		{"empty fields", `{"error":{"name":"","message":""}}`, true, "", ""},
		{"missing fields", `{"error":{}}`, true, "", ""},
		{"numeric name", `{"error":{"name":404,"message":"denied"}}`, true, "404", "denied"},
		{"numeric message", `{"error":{"name":"invalid","message":42}}`, true, "invalid", "42"},
		{"error not first", `{"data":1,"error":{"name":"x","message":"denied"}}`, true, "x", "denied"},
		{"extra error fields", `{"error":{"code":1,"name":"denied","message":"m"}}`, true, "denied", "m"},
		{"empty name with message", `{"error":{"name":"","message":"m"}}`, true, "", "m"},
		{"null name", `{"error":{"name":null,"message":"m"}}`, true, "", "m"},
		{"null error", `{"error":null}`, false, "", ""},
		{"unrelated object", `{"message":"not nested"}`, false, "", ""},
		{"malformed", `{"error":{"name":"invalid"`, false, "", ""},
		{"wrong envelope type", `{"error":[]}`, false, "", ""},
		{"empty body", ``, false, "", ""},
		{"first JSON value", `{"error":{"name":"invalid"}} {"extra":true}`, true, "invalid", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			matched, err := decodeError(strings.NewReader(tc.body), http.StatusBadRequest)
			if matched != tc.matched {
				t.Fatalf("matched=%v, want %v (error=%v)", matched, tc.matched, err)
			}
			client := newStubClient(func(req *http.Request) (*http.Response, error) {
				return newResponse(http.StatusBadRequest, tc.body), nil
			})
			_, requestErr := client.ListMarketCodes(context.Background(), false)
			if !tc.matched {
				if err != nil {
					t.Fatalf("unmatched decoder returned %v", err)
				}
				if requestErr == nil || requestErr.Error() != "API 요청 실패 (상태 코드 400)" {
					t.Fatalf("fallback error = %v", requestErr)
				}
				return
			}
			var apiErr ErrorResponse
			if !errors.As(err, &apiErr) || apiErr.ErrorInfo.Name != tc.errName || apiErr.ErrorInfo.Message != tc.message {
				t.Fatalf("decoder error = %#v", err)
			}
			want := "API 에러: " + tc.message + " (코드: " + tc.errName + ")"
			if err.Error() != want {
				t.Fatalf("error text=%q, want %q", err.Error(), want)
			}
			if !errors.Is(requestErr, apiErr) || requestErr.Error() != want {
				t.Fatalf("request error=%#v, want %#v", requestErr, apiErr)
			}
		})
	}
}

func TestErrorDecoding_BithumbErrorJSON_ReturnsError(t *testing.T) {
	client := newStubClient(func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusBadRequest, `{"error":{"message":"잘못된 요청입니다","name":"Bad Request"}}`), nil
	})

	_, err := client.ListMarketCodes(context.Background(), false)
	if err == nil {
		t.Fatal("expected error for 400 response, got nil")
	}
	var apiErr ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected ErrorResponse, got %T: %v", err, err)
	}
	if apiErr.ErrorInfo.Name != "Bad Request" || apiErr.ErrorInfo.Message != "잘못된 요청입니다" {
		t.Errorf("decoded error fields mismatch: %+v", apiErr.ErrorInfo)
	}
	if !strings.Contains(err.Error(), "API 에러") || !strings.Contains(err.Error(), "Bad Request") {
		t.Errorf("error string mismatch: %q", err.Error())
	}
}
