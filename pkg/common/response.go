package common

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/goccy/go-json"
)

const maxPooledResponseBodySize = 1 << 20 // 1 MiB

var responseBufPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

func putResponseBuf(buf *bytes.Buffer) {
	if buf == nil || buf.Cap() > maxPooledResponseBodySize {
		return
	}
	buf.Reset()
	responseBufPool.Put(buf)
}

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
	var pooledBuf *bytes.Buffer
	isDebug := p.debugWriter != nil
	if isDebug {
		var readErr error
		body, readErr = io.ReadAll(res.Body)
		if readErr != nil {
			return fmt.Errorf("응답 본문 읽기 실패: %w", readErr)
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
			matched, decodeErr := p.ErrorDecoder(bodyReader, res.StatusCode)
			if matched {
				// ## 5xx 인데 본문이 거래소 에러 JSON 인 경우
				//
				// 그대로 돌려주면 상태 코드가 사라지고 "API 에러: … (코드: X)"
				// 만 남습니다. 그러면 isUnknownOutcome 이 5xx 를 못 보고
				// **확실한 거부**로 분류해, 요청이 실제로 접수됐을 수 있는
				// 주문을 재시도합니다(7차 리뷰 F4).
				//
				// 상태 코드가 5xx 라는 사실 자체가 "체결 여부 불명" 의
				// 근거이므로 문구에 남깁니다. 4xx 는 거래소가 명확히
				// 거부한 것이라 그대로 둡니다.
				if res.StatusCode >= 500 {
					return fmt.Errorf("API 요청 실패 (상태 코드 %d): %w", res.StatusCode, decodeErr)
				}
				return decodeErr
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
		pooledBuf = responseBufPool.Get().(*bytes.Buffer)
		pooledBuf.Reset()
		var first [512]byte
		n, readErr := res.Body.Read(first[:])
		if n > 0 {
			pooledBuf.Write(first[:n])
		}
		if readErr == nil {
			if _, readErr = pooledBuf.ReadFrom(res.Body); readErr != nil {
				putResponseBuf(pooledBuf)
				return fmt.Errorf("응답 본문 읽기 실패: %w", readErr)
			}
		} else if readErr != io.EOF {
			putResponseBuf(pooledBuf)
			return fmt.Errorf("응답 본문 읽기 실패: %w", readErr)
		}
		bodyFullyRead = true
		body = pooledBuf.Bytes()
		defer putResponseBuf(pooledBuf)
	}

	if p.ErrorDecoder != nil && isErrorEnvelope(body) {
		if matched, decodeErr := p.ErrorDecoder(bytes.NewReader(body), res.StatusCode); matched {
			return decodeErr
		}
	}

	if err := json.Unmarshal(body, result); err == nil {
		return nil
	}

	if err := json.NewDecoder(bytes.NewReader(body)).Decode(result); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		if p.ErrorDecoder != nil {
			fallbackBody := body
			if pooledBuf != nil {
				fallbackBody = append([]byte(nil), body...)
			}
			matched, decodeErr := p.ErrorDecoder(bytes.NewReader(fallbackBody), res.StatusCode)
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
