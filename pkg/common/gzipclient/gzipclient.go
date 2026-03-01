// package gzipclient는 gzip 압축 응답을 자동 처리하는 http.Transport를 제공합니다.
package gzipclient

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/klauspost/compress/gzip"
)

// gzPool은 gzip.Reader 객체 재사용으로 GC 부담을 줄입니다.
var gzPool = sync.Pool{
	New: func() any {
		return new(gzip.Reader)
	},
}

// gzipTransport는 gzip 응답을 처리하는 http.RoundTripper 구현체입니다.
type gzipTransport struct {
	// base는 실제 요청을 처리할 기본 RoundTripper입니다. (nil이면 http.DefaultTransport)
	base http.RoundTripper
}

// RoundTrip은 요청에 gzip 헤더를 추가하고 응답의 압축을 해제합니다.
func (t *gzipTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Accept-Encoding 헤더가 없으면 gzip을 추가합니다.
	if req.Header.Get("Accept-Encoding") == "" {
		req.Header.Set("Accept-Encoding", "gzip")
	}

	// 기본 트랜스포트로 요청을 전달합니다.
	res, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	// gzip 응답이 아니면 그대로 반환합니다.
	if res.Header.Get("Content-Encoding") != "gzip" {
		return res, nil
	}

	// 204 No Content는 바디가 없으므로 원본 응답을 그대로 반환합니다.
	if res.StatusCode == http.StatusNoContent {
		res.Header.Del("Content-Encoding")
		return res, nil
	}

	// 빈 바디인 경우 gzip.Reader.Reset이 EOF 에러를 반환할 수 있으므로
	// Content-Length가 명시적으로 0인 경우 원본 응답을 그대로 반환합니다.
	if res.ContentLength == 0 {
		res.Header.Del("Content-Encoding")
		return res, nil
	}

	// Content-Length 헤더가 없는 경우(-1), 실제로 데이터가 존재하는지 확인합니다.
	// Transfer-Encoding: chunked 등에서 빈 바디가 올 수 있으므로
	// bufio.Reader의 Peek을 사용하여 1바이트라도 데이터가 있는지 검사합니다.
	if res.ContentLength < 0 {
		bufReader := bufio.NewReader(res.Body)
		res.Body = struct {
			io.Reader
			io.Closer
		}{bufReader, res.Body}

		if _, err := bufReader.Peek(1); err != nil {
			if err == io.EOF {
				// 실제로 빈 바디인 경우
				res.Header.Del("Content-Encoding")
				return res, nil
			}
			// 기타 에러는 그대로 반환
			return nil, fmt.Errorf("응답 바디 확인 실패: %w", err)
		}
		// 데이터가 존재하면 gzip 처리 계속 진행 (res.Body는 이미 bufio.Reader로 래핑됨)
	}

	// Pool에서 gzip.Reader를 가져옵니다.
	gz := gzPool.Get().(*gzip.Reader)
	origBody := res.Body
	if err := gz.Reset(origBody); err != nil {
		gzPool.Put(gz)
		_ = origBody.Close()
		return nil, fmt.Errorf("gzip reader 초기화 실패: %w", err)
	}

	// 응답 본문을 압축 해제 스트림으로 교체합니다.
	res.Body = &pooledReadCloser{
		gz:     gz,
		closer: origBody,
	}

	// 불필요한 응답 헤더를 제거합니다.
	res.Header.Del("Content-Encoding")
	res.Header.Del("Content-Length")

	return res, nil
}

// pooledReadCloser는 Close 시 gzip.Reader를 풀에 반환하는 ReadCloser입니다.
type pooledReadCloser struct {
	gz     *gzip.Reader
	closer io.Closer
}

func (p *pooledReadCloser) Read(buf []byte) (int, error) {
	return p.gz.Read(buf)
}

// Close는 gzip.Reader를 풀에 반환하고 원본 응답 본문을 닫습니다.
// HTTP/1.1 Keep-Alive 커넥션 재사용을 위해 남은 데이터를 모두 소진(Draining)한 후 닫습니다.
func (p *pooledReadCloser) Close() error {
	// Keep-Alive 커넥션 재사용을 위해 남은 데이터를 모두 읽어 소진합니다.
	_, _ = io.Copy(io.Discard, p.gz)
	_ = p.gz.Close()
	gzPool.Put(p.gz)
	return p.closer.Close()
}

// New는 gzip 압축을 자동 처리하는 http.Client를 반환합니다.
// baseClient를 지정하여 설정을 상속할 수 있습니다.
// 퀀트 시스템 성능을 위해 MaxIdleConnsPerHost를 기본 2에서 100으로 상향 조정합니다.
func New(baseClient *http.Client) *http.Client {
	if baseClient == nil {
		baseClient = &http.Client{}
	}

	rt := baseClient.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}

	// 기본 트랜스포트의 DisableCompression을 활성화하여 중복 압축 해제를 방지합니다.
	// 부작용을 막기 위해 트랜스포트를 복제해서 사용합니다.
	if tr, ok := rt.(*http.Transport); ok {
		clonedTr := tr.Clone()
		clonedTr.DisableCompression = true
		if clonedTr.MaxIdleConnsPerHost < 100 {
			clonedTr.MaxIdleConnsPerHost = 100
		}
		rt = clonedTr
	}

	// 기본 클라이언트를 복사하고 Transport만 교체합니다.
	client := *baseClient
	client.Transport = &gzipTransport{base: rt}
	return &client
}
