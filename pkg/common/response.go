package common

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/goccy/go-json"
)

func (p *BaseClient) send(req *http.Request, result any) error {
	client := p.HttpClient
	if client == nil {
		client = http.DefaultClient
	}

	if p.debugWriter != nil {
		p.debugMu.Lock()
		writeDebugRequest(p.debugWriter, req)
		p.debugMu.Unlock()
	}

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("API 요청 실패: %w", err)
	}

	// Only drain the response body once it has been fully consumed (reading to
	// EOF recycles the connection for keep-alive). Early-return paths such as
	// result == nil or a matched ErrorDecoder may leave a slow or unbounded
	// stream behind, so those close the body directly instead of waiting for
	// EOF that may never arrive.
	bodyFullyRead := false
	defer func() {
		if bodyFullyRead {
			drainAndClose(res.Body)
			return
		}
		_ = res.Body.Close()
	}()

	var body []byte
	isDebug := p.debugWriter != nil
	if isDebug {
		var err error
		body, err = io.ReadAll(res.Body)
		if err != nil {
			return fmt.Errorf("응답 본문 읽기 실패: %w", err)
		}
		bodyFullyRead = true

		p.debugMu.Lock()
		writeDebugResponse(p.debugWriter, res, body, p.debugBodyPreviewSize)
		p.debugMu.Unlock()
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		if p.ErrorDecoder != nil {
			var bodyReader io.Reader = res.Body
			if isDebug {
				bodyReader = bytes.NewReader(body)
			}
			matched, err := p.ErrorDecoder(bodyReader, res.StatusCode)
			if matched {
				return err
			}
		}
		return fmt.Errorf("API 요청 실패 (상태 코드 %d)", res.StatusCode)
	}

	if res.StatusCode == http.StatusNoContent {
		return nil
	}

	if result == nil {
		return nil
	}

	if !isDebug {
		body, err = io.ReadAll(res.Body)
		if err != nil {
			return fmt.Errorf("응답 본문 읽기 실패: %w", err)
		}
		bodyFullyRead = true
	}

	if err := json.NewDecoder(bytes.NewReader(body)).Decode(result); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		if p.ErrorDecoder != nil {
			matched, decodeErr := p.ErrorDecoder(bytes.NewReader(body), res.StatusCode)
			if matched {
				return decodeErr
			}
		}
		return fmt.Errorf("JSON 파싱 실패: %w", err)
	}

	return nil
}

func drainAndClose(r io.ReadCloser) {
	_, _ = io.Copy(io.Discard, r)
	_ = r.Close()
}
