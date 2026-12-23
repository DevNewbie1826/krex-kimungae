package common

import "fmt"

// HTTPError 는 HTTP 응답 처리 중 발생한 오류를 상태 코드와 함께 전달합니다.
//
// StatusCode 로 4xx(확실한 거부)와 5xx(결과 불명)를 구분할 수 있고,
// Err 로 감싼 원래 오류(거래소 ErrorResponse, JSON 파싱 오류, 본문 읽기 오류 등)를
// errors.Is/errors.As 로 꺼낼 수 있습니다.
//
// 호출자는 오류 문구를 문자열로 비교하는 대신 errors.As 로 상태 코드를
// 확인하는 것이 좋습니다.
//
//	var httpErr common.HTTPError
//	if errors.As(err, &httpErr) && httpErr.StatusCode >= 500 {
//		// 5xx 응답은 요청이 접수됐을 수 있으므로 재시도 여부를 신중히 정해야 합니다.
//	}
//
// HTTPError{StatusCode: ..., Err: ...} 로 직접 만들면 내부 문구가 비어 있어
// Error 는 다음 규칙으로 기존 형식의 문구를 만듭니다.
//   - Err 가 nil 이면 "API 요청 실패 (상태 코드 %d)"
//   - 5xx 이면 "API 요청 실패 (상태 코드 %d): <Err>"
//   - 그 외 상태 코드이면 "<Err>"
type HTTPError struct {
	// StatusCode 는 HTTP 응답 상태 코드입니다.
	StatusCode int
	// Err 는 감싼 원래 오류입니다. 없으면 nil 입니다.
	Err error

	message string
}

// Error 는 응답 처리 경로의 기존 오류 문구를 그대로 반환합니다.
func (e HTTPError) Error() string {
	if e.message != "" {
		return e.message
	}
	if e.Err == nil {
		return fmt.Sprintf("API 요청 실패 (상태 코드 %d)", e.StatusCode)
	}
	if e.StatusCode >= 500 {
		return fmt.Sprintf("API 요청 실패 (상태 코드 %d): %s", e.StatusCode, e.Err.Error())
	}
	return e.Err.Error()
}

// Unwrap 은 감싼 원래 오류를 반환합니다.
func (e HTTPError) Unwrap() error {
	return e.Err
}

// newStatusHTTPError 는 상태 코드만 담은 기존 문구의 오류를 만듭니다.
// cause 가 있으면 문구는 그대로 두고 Err 로만 보존합니다.
func newStatusHTTPError(statusCode int, cause error) HTTPError {
	return HTTPError{
		StatusCode: statusCode,
		Err:        cause,
		message:    fmt.Sprintf("API 요청 실패 (상태 코드 %d)", statusCode),
	}
}

// newWrappedHTTPError 는 디코더가 돌려준 오류를 기존 문구 그대로 감쌉니다.
// 5xx 는 "API 요청 실패 (상태 코드 %d): <원래 오류>", 그 외는 원래 오류 문구입니다.
func newWrappedHTTPError(statusCode int, err error) HTTPError {
	message := err.Error()
	if statusCode >= 500 {
		message = fmt.Sprintf("API 요청 실패 (상태 코드 %d): %s", statusCode, message)
	}
	return HTTPError{
		StatusCode: statusCode,
		Err:        err,
		message:    message,
	}
}

// newParseHTTPError 는 JSON 파싱 실패를 기존 문구 그대로 감쌉니다.
func newParseHTTPError(statusCode int, err error) HTTPError {
	return HTTPError{
		StatusCode: statusCode,
		Err:        err,
		message:    fmt.Sprintf("JSON 파싱 실패: %s", err.Error()),
	}
}
