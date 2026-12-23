package upbit

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDecodeError_PreservesDetailsAndFallback(t *testing.T) {
	// Given
	readErr := errors.New("response reader failed")
	tests := []struct {
		name    string
		body    io.Reader
		matched bool
		message string
		code    string
	}{
		{"name only", strings.NewReader(`{"error":{"name":"invalid_query"}}`), true, "", "invalid_query"},
		{"message only", strings.NewReader(`{"error":{"message":"invalid request"}}`), true, "invalid request", ""},
		{"both", strings.NewReader(`{"error":{"message":"invalid request","name":"invalid_query"}}`), true, "invalid request", "invalid_query"},
		{"whitespace name with message", strings.NewReader(`{"error":{"message":" invalid request ","name":" \t"}}`), true, " invalid request ", " \t"},
		{"whitespace message with name", strings.NewReader(`{"error":{"message":" \n","name":" invalid_query "}}`), true, " \n", " invalid_query "},
		{"whitespace only", strings.NewReader(`{"error":{"message":" \n\t","name":"\u2003"}}`), true, " \n\t", "\u2003"},
		{"empty details", strings.NewReader(`{"error":{"message":"","name":""}}`), true, "", ""},
		{"missing error object", strings.NewReader(`{"error":{}}`), true, "", ""},
		{"missing details", strings.NewReader(`{}`), false, "", ""},
		{"numeric name", strings.NewReader(`{"error":{"name":404,"message":"denied"}}`), true, "denied", "404"},
		{"numeric message", strings.NewReader(`{"error":{"name":"invalid","message":42}}`), true, "42", "invalid"},
		{"error not first", strings.NewReader(`{"data":1,"error":{"name":"x","message":"denied"}}`), true, "denied", "x"},
		{"extra error fields", strings.NewReader(`{"error":{"code":1,"name":"denied","message":"m"}}`), true, "m", "denied"},
		{"empty name with message", strings.NewReader(`{"error":{"name":"","message":"m"}}`), true, "m", ""},
		{"null name", strings.NewReader(`{"error":{"name":null,"message":"m"}}`), true, "m", ""},
		{"null error", strings.NewReader(`{"error":null}`), false, "", ""},
		{"null body", strings.NewReader(`null`), false, "", ""},
		{"empty body", strings.NewReader(""), false, "", ""},
		{"malformed", strings.NewReader(`{"error":{"name":"invalid_query"`), false, "", ""},
		{"wrong field type", strings.NewReader(`{"error":{"name":42}}`), true, "", "42"},
		{"reader error", iotest.ErrReader(readErr), false, "", ""},
		{"partial reader error", io.MultiReader(strings.NewReader(`{"error":`), iotest.ErrReader(readErr)), false, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			matched, err := decodeError(tt.body, http.StatusBadRequest)

			// Then
			if matched != tt.matched {
				t.Fatalf("matched = %v, want %v (err=%v)", matched, tt.matched, err)
			}
			if !tt.matched {
				if err != nil {
					t.Fatalf("unmatched error = %v, want nil", err)
				}
				return
			}
			apiErr, ok := err.(ErrorResponse)
			if !ok {
				t.Fatalf("error type = %T, want ErrorResponse value", err)
			}
			if apiErr.ErrorInfo.Message != tt.message || apiErr.ErrorInfo.Name != tt.code {
				t.Fatalf("error details = %+v, want message=%q name=%q", apiErr, tt.message, tt.code)
			}
			wantText := "API 에러: " + tt.message + " (코드: " + tt.code + ")"
			if err.Error() != wantText {
				t.Fatalf("error text = %q, want %q", err.Error(), wantText)
			}
		})
	}
}

func TestErrorDecoding_HTTPFallbackAndDetails(t *testing.T) {
	// Given
	tests := []struct {
		name string
		body string
		want string
		api  bool
	}{
		{"name only", `{"error":{"name":"invalid_query"}}`, "API 에러:  (코드: invalid_query)", true},
		{"message only", `{"error":{"message":"invalid request"}}`, "API 에러: invalid request (코드: )", true},
		{"whitespace", `{"error":{"name":" \t","message":"\n"}}`, "API 에러: \n (코드:  \t)", true},
		{"empty fields", `{"error":{"name":"","message":""}}`, "API 에러:  (코드: )", true},
		{"empty error object", `{"error":{}}`, "API 에러:  (코드: )", true},
		{"numeric name", `{"error":{"name":404,"message":"denied"}}`, "API 에러: denied (코드: 404)", true},
		{"error not first", `{"data":1,"error":{"name":"x","message":"denied"}}`, "API 에러: denied (코드: x)", true},
		{"malformed", `{"error":`, "API 요청 실패 (상태 코드 400)", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/accounts" {
					t.Errorf("request = %s %s, want GET /v1/accounts", r.Method, r.URL.Path)
				}
				w.WriteHeader(http.StatusBadRequest)
				if _, err := io.WriteString(w, tt.body); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer server.Close()
			client := NewClient("test-access-key", "test-secret-key")
			client.BaseUrl = server.URL
			client.HttpClient = server.Client()

			// When
			accounts, err := client.GetAccounts(context.Background())

			// Then
			if accounts != nil || err == nil || err.Error() != tt.want {
				t.Fatalf("GetAccounts = (%v, %v), want (nil, %q)", accounts, err, tt.want)
			}
			var apiErr ErrorResponse
			if got := errors.As(err, &apiErr); got != tt.api {
				t.Fatalf("ErrorResponse match = %v, want %v", got, tt.api)
			}
		})
	}
}

func TestErrorDecoding_UpbitErrorJSON_ReturnsErrorWithMessage(t *testing.T) {
	c := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return newResponse(http.StatusUnauthorized, `{"error":{"message":"잘못된 요청입니다","name":"invalid_query"}}`), nil
	})

	_, err := c.GetAccounts(context.Background())
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
	var apiErr ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected ErrorResponse, got %T: %v", err, err)
	}
	if apiErr.ErrorInfo.Message != "잘못된 요청입니다" || apiErr.ErrorInfo.Name != "invalid_query" {
		t.Fatalf("decoded error mismatch: %+v", apiErr)
	}
	if !strings.Contains(err.Error(), "잘못된 요청입니다") || !strings.Contains(err.Error(), "invalid_query") {
		t.Fatalf("error message should carry message and code: %v", err)
	}
}
