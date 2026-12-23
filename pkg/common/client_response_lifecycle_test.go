package common

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type clientObservedBody struct {
	data     string
	readErr  error
	closeErr error
	events   *[]string
}

func (b *clientObservedBody) Read(p []byte) (int, error) {
	if b.data != "" {
		*b.events = append(*b.events, "data")
		n := copy(p, b.data)
		b.data = b.data[n:]
		return n, b.readErr
	}
	*b.events = append(*b.events, "eof")
	return 0, io.EOF
}

func (b *clientObservedBody) Close() error {
	*b.events = append(*b.events, "close")
	return b.closeErr
}

func TestSend_ResponseLifecycle(t *testing.T) {
	readErr := errors.New("body interrupted")
	businessErr := errors.New("business error")
	cases := []struct {
		name        string
		status      int
		body        string
		nilResult   bool
		decoder     bool
		consume     bool
		matched     bool
		readErr     error
		wantErr     error
		wantText    string
		wantOK      bool
		plainEvents string
		debugEvents string
	}{
		{name: "success", status: 200, body: `{"ok":true}`, wantOK: true, plainEvents: "data,eof,eof,close", debugEvents: "data,eof,eof,close"},
		{name: "empty", status: 200, decoder: true, wantText: "JSON 파싱 실패:", plainEvents: "eof,decode,eof,close", debugEvents: "eof,decode,eof,close"},
		{name: "nil result", status: 200, body: `{"ok":true}`, nilResult: true, plainEvents: "close", debugEvents: "data,eof,eof,close"},
		{name: "no content", status: 204, body: "not json", decoder: true, plainEvents: "close", debugEvents: "data,eof,eof,close"},
		{name: "status matched early", status: 400, body: "unread", decoder: true, matched: true, wantErr: businessErr, plainEvents: "decode,close", debugEvents: "data,eof,decode,eof,close"},
		{name: "status matched consumed", status: 400, body: "business payload", decoder: true, consume: true, matched: true, wantErr: businessErr, plainEvents: "decode,data,eof,close", debugEvents: "data,eof,decode,eof,close"},
		{name: "status unmatched", status: 400, body: "business payload", decoder: true, consume: true, wantText: "API 요청 실패 (상태 코드 400)", plainEvents: "decode,data,eof,close", debugEvents: "data,eof,decode,eof,close"},
		{name: "status without decoder", status: 500, body: "unread", wantText: "API 요청 실패 (상태 코드 500)", plainEvents: "close", debugEvents: "data,eof,eof,close"},
		{name: "fallback matched", status: 200, body: `{"ok":true,"count":"bad"}`, decoder: true, consume: true, matched: true, wantErr: businessErr, wantOK: true, plainEvents: "data,eof,decode,eof,close", debugEvents: "data,eof,decode,eof,close"},
		{name: "fallback unmatched", status: 200, body: `{"ok":true,"count":"bad"}`, decoder: true, consume: true, wantText: "JSON 파싱 실패:", wantOK: true, plainEvents: "data,eof,decode,eof,close", debugEvents: "data,eof,decode,eof,close"},
		{name: "read failure", status: 200, body: `{"ok":true}`, decoder: true, readErr: readErr, wantErr: readErr, wantText: "응답 본문 읽기 실패: body interrupted", plainEvents: "data,close", debugEvents: "data,close"},
	}
	for _, debug := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("debug=%t/%s", debug, tc.name), func(t *testing.T) {
				// Given
				var events []string
				body := &clientObservedBody{data: tc.body, readErr: tc.readErr, closeErr: errors.New("close error"), events: &events}
				var out struct {
					OK    bool `json:"ok"`
					Count int  `json:"count"`
				}
				client := &BaseClient{HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
					res := newResponse(tc.status, "")
					res.Body = body
					return res, nil
				})}
				if debug {
					client.debugWriter = io.Discard
				}
				if tc.decoder {
					client.ErrorDecoder = func(r io.Reader, status int) (bool, error) {
						events = append(events, "decode")
						if status != tc.status || out.OK != tc.wantOK {
							t.Fatalf("decoder order/status: status=%d out=%+v", status, out)
						}
						if tc.consume {
							got, err := io.ReadAll(r)
							if err != nil || string(got) != tc.body {
								t.Fatalf("decoder body=%q err=%v", got, err)
							}
						}
						return tc.matched, businessErr
					}
				}
				var result any = &out
				if tc.nilResult {
					result = nil
				}
				// When
				err := client.DoQuery(context.Background(), http.MethodGet, false, "https://api.test/v1", nil, result)
				// Then
				if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
					t.Fatalf("error=%v want identity=%v", err, tc.wantErr)
				}
				if tc.matched && !errors.Is(err, businessErr) {
					t.Fatalf("decoder error identity changed: %v", err)
				}
				if tc.wantText != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.wantText)) {
					t.Fatalf("error=%v want prefix=%q", err, tc.wantText)
				}
				if tc.wantErr == nil && tc.wantText == "" && err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if out.OK != tc.wantOK {
					t.Fatalf("decoded OK=%t want=%t", out.OK, tc.wantOK)
				}
				wantEvents := tc.plainEvents
				if debug {
					wantEvents = tc.debugEvents
				}
				if got := strings.Join(events, ","); got != wantEvents {
					t.Fatalf("events=%s want=%s", got, wantEvents)
				}
			})
		}
	}
}

func TestSend_DebugReadFailurePrecedesEarlyReturn(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent, http.StatusBadRequest} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			// Given
			readErr := errors.New("debug read failure")
			var events []string
			client := &BaseClient{
				debugWriter: io.Discard,
				HttpClient: newHTTPClient(func(*http.Request) (*http.Response, error) {
					res := newResponse(status, "")
					res.Body = &clientObservedBody{data: "partial", readErr: readErr, events: &events}
					return res, nil
				}),
				ErrorDecoder: func(io.Reader, int) (bool, error) {
					t.Fatal("decoder ran before read failure")
					return false, nil
				},
			}
			// When
			err := client.DoQuery(context.Background(), http.MethodGet, false, "https://api.test/v1", nil, nil)
			// Then
			if !errors.Is(err, readErr) || err.Error() != "응답 본문 읽기 실패: debug read failure" {
				t.Fatalf("error=%v", err)
			}
			if got := strings.Join(events, ","); got != "data,close" {
				t.Fatalf("events=%s", got)
			}
		})
	}
}
