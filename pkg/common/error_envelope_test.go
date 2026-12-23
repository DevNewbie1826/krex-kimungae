package common_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNewbie1826/krex/pkg/common"
)

type errorEnvelopeTransport func(*http.Request) (*http.Response, error)

func (f errorEnvelopeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newErrorEnvelopeClient(status int, body string, decoder common.ErrorDecoder) *common.BaseClient {
	c := common.NewClient("https://api.test", "", "", "", nil, decoder)
	c.HttpClient = &http.Client{Transport: errorEnvelopeTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	return c
}

func TestClient_2xxErrorEnvelope_ConsultsDecoderBeforeDecode(t *testing.T) {
	bodies := []struct {
		name string
		body string
	}{
		{"name first", `{"error":{"name":"insufficient_funds_ask","message":"denied"}}`},
		{"message first", `{"error":{"message":"denied","name":"insufficient_funds_ask"}}`},
		{"whitespace", " \n\t{ \"error\" : { \"name\" : \"insufficient_funds_ask\" } }\n"},
		{"name only", `{"error":{"name":"insufficient_funds_ask"}}`},
		{"message only", `{"error":{"message":"denied"}}`},
		{"error not first", `{"status":"fail","error":{"name":"denied","message":"m"}}`},
		{"extra top-level keys", `{"ok":true,"error":{"name":"denied","message":"m"},"tail":[1,2]}`},
		{"inner extra key", `{"error":{"code":1,"name":"denied","message":"m"}}`},
		{"empty name", `{"error":{"name":"","message":"m"}}`},
		{"numeric name", `{"error":{"name":404,"message":"m"}}`},
		{"empty object", `{"error":{}}`},
		{"empty fields", `{"error":{"name":"","message":""}}`},
		{"whitespace empty object", `{"status":"fail", "error" : { }}`},
		{"duplicate error first null", `{"error":null,"error":{}}`},
		{"escaped nested values before error", `{"data":"a\"b","nested":{"x":[1,{"y":"}"}]},"error":{}}`},
	}

	for _, tc := range bodies {
		t.Run(tc.name, func(t *testing.T) {
			sentinel := errors.New("exchange rejected request")
			var gotStatus int
			var gotBody string
			decoder := func(r io.Reader, status int) (bool, error) {
				gotStatus = status
				b, err := io.ReadAll(r)
				if err != nil {
					t.Fatalf("read decoder body: %v", err)
				}
				gotBody = string(b)
				return true, sentinel
			}
			c := newErrorEnvelopeClient(http.StatusOK, tc.body, decoder)
			var out struct {
				OrderID string `json:"order_id"`
			}

			err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, &out)

			if !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want decoder error", err)
			}
			if gotStatus != http.StatusOK || gotBody != tc.body {
				t.Fatalf("decoder input = (%d, %q), want (200, %q)", gotStatus, gotBody, tc.body)
			}
		})
	}
}

func TestClient_2xxNonEnvelope_DoesNotConsultDecoder(t *testing.T) {
	type result struct {
		OK     bool   `json:"ok"`
		Status int    `json:"status"`
		Msg    string `json:"msg"`
	}
	tests := []struct {
		name string
		body string
		want result
	}{
		{"plain object with error text", `{"ok":true,"msg":"error text"}`, result{OK: true, Msg: "error text"}},
		{"binance msg no error", `{"status":1,"msg":"no error"}`, result{Status: 1, Msg: "no error"}},
		{"binance msg error", `{"status":1,"msg":"error"}`, result{Status: 1, Msg: "error"}},
		{"error null", `{"error":null,"ok":true}`, result{OK: true}},
		{"error string", `{"error":"none","ok":true}`, result{OK: true}},
		{"error string error", `{"error":"error","ok":true}`, result{OK: true}},
		{"error array", `{"error":[],"ok":true}`, result{OK: true}},
		{"error array with object", `{"error":[{"name":"x"}],"ok":true}`, result{OK: true}},
		{"error number", `{"error":123,"ok":true}`, result{OK: true}},
		{"error boolean", `{"error":true,"ok":true}`, result{OK: true}},
		{"nested error not top-level", `{"data":{"error":{"name":"x"}},"ok":true}`, result{OK: true}},
		{"escaped error text in value", `{"ok":true,"msg":"\"error\":{}"}`, result{OK: true, Msg: `"error":{}`}},
		{"error null with status", `{"error":null,"status":1,"msg":"ok"}`, result{Status: 1, Msg: "ok"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoderCalled := false
			decoder := func(io.Reader, int) (bool, error) {
				decoderCalled = true
				return true, errors.New("decoder must not run")
			}
			c := newErrorEnvelopeClient(http.StatusOK, tt.body, decoder)
			var out result

			err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, &out)

			if err != nil {
				t.Fatalf("DoQuery error = %v", err)
			}
			if decoderCalled {
				t.Fatal("ErrorDecoder called for non-envelope response")
			}
			if out != tt.want {
				t.Fatalf("result = %+v, want %+v", out, tt.want)
			}
		})
	}
}

func TestClient_2xxNonObjectBodies_DoNotConsultDecoder(t *testing.T) {
	bodies := []struct {
		name string
		body string
	}{
		{"null", `null`},
		{"number", `123`},
		{"string", `"error"`},
		{"string with error object text", `"{\"error\":{}}"`},
		{"boolean", `true`},
		{"empty array", `[]`},
		{"array with error object", `[{"error":{"name":"x"}}]`},
		{"array with leading whitespace", "  \n[1,2]"},
	}

	for _, tc := range bodies {
		t.Run(tc.name, func(t *testing.T) {
			decoderCalled := false
			decoder := func(io.Reader, int) (bool, error) {
				decoderCalled = true
				return true, errors.New("decoder must not run")
			}
			c := newErrorEnvelopeClient(http.StatusOK, tc.body, decoder)
			var out any

			err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, &out)

			if err != nil {
				t.Fatalf("DoQuery error = %v", err)
			}
			if decoderCalled {
				t.Fatal("ErrorDecoder called for non-object body")
			}
		})
	}
}

func TestClient_2xxArray_DoesNotConsultDecoder(t *testing.T) {
	decoderCalled := false
	decoder := func(io.Reader, int) (bool, error) {
		decoderCalled = true
		return true, errors.New("decoder must not run")
	}
	c := newErrorEnvelopeClient(http.StatusOK, `[{"ok":true,"msg":"error"},{"ok":false,"msg":"no error"}]`, decoder)
	var out []struct {
		OK  bool   `json:"ok"`
		Msg string `json:"msg"`
	}

	err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, &out)

	if err != nil {
		t.Fatalf("DoQuery error = %v", err)
	}
	if decoderCalled {
		t.Fatal("ErrorDecoder called for array response")
	}
	if len(out) != 2 || !out[0].OK || out[0].Msg != "error" || out[1].OK || out[1].Msg != "no error" {
		t.Fatalf("result = %+v", out)
	}
}

func TestClient_2xxErrorEnvelope_DecoderNotMatched_DecodesResult(t *testing.T) {
	decoderCalled := false
	decoder := func(io.Reader, int) (bool, error) {
		decoderCalled = true
		return false, nil
	}
	c := newErrorEnvelopeClient(http.StatusOK, `{"error":{"name":"not-an-error-for-this-client"},"ok":true}`, decoder)
	var out struct {
		OK bool `json:"ok"`
	}

	err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, &out)

	if err != nil {
		t.Fatalf("DoQuery error = %v", err)
	}
	if !decoderCalled {
		t.Fatal("ErrorDecoder was not consulted for envelope-shaped response")
	}
	if !out.OK {
		t.Fatalf("result = %+v, want OK true", out)
	}
}

func TestClient_2xxErrorEnvelope_NoContentAndNilResultSkipDecoder(t *testing.T) {
	tests := []struct {
		name   string
		status int
		result any
	}{
		{"no content", http.StatusNoContent, &struct{}{}},
		{"nil result", http.StatusOK, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoderCalled := false
			decoder := func(io.Reader, int) (bool, error) {
				decoderCalled = true
				return true, errors.New("decoder must not run")
			}
			c := newErrorEnvelopeClient(tt.status, `{"error":{"name":"x","message":"y"}}`, decoder)

			err := c.DoQuery(context.Background(), http.MethodGet, false, "/v2/orders", nil, tt.result)

			if err != nil {
				t.Fatalf("DoQuery error = %v", err)
			}
			if decoderCalled {
				t.Fatal("ErrorDecoder called")
			}
		})
	}
}
