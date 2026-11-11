// package gzipclient는 gzip 압축 응답을 자동 처리하는 http.Transport를 제공합니다.
package gzipclient

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/klauspost/compress/gzip"
)

// errReadClosed는 Close 이후에 Read를 호출하면 반환되는 에러입니다.
var errReadClosed = errors.New("닫힌 응답 바디에서 Read 호출")

// gzPool은 gzip.Reader 객체 재사용으로 GC 부담을 줄입니다.
var gzPool = sync.Pool{
	New: func() any {
		return new(gzip.Reader)
	},
}

// inputPool reuses the external 4096-byte buffer used by both Peek and gzip.
// Its checkout has the same readSerial-protected lifetime as the gzip reader.
var inputPool = sync.Pool{
	New: func() any { return bufio.NewReaderSize(nil, 4096) },
}

// resetGzipHeader supplies only the fixed header consumed by gzip.Reset. A valid
// header makes Reset clear the inflater's source/error references too; EOF alone
// resets only gzip's state. It is stateless and safe for concurrent closes.
type resetGzipHeader struct{}

func (resetGzipHeader) Read(p []byte) (int, error) {
	return copy(p, "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\xff"), io.EOF
}

// gzipTransport는 gzip 응답을 처리하는 http.RoundTripper 구현체입니다.
type gzipTransport struct {
	// base는 New에서 기본값을 결정한 non-nil RoundTripper입니다.
	base http.RoundTripper
}

// CloseIdleConnections는 base RoundTripper가 CloseIdleConnections 메서드를 구현하고 있다면
// 이를 전달하여 idle 연결을 정리합니다.
func (t *gzipTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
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

	// Content-Length가 명시적으로 0인 경우 빈 바디이므로 원본 응답을 그대로 반환합니다.
	// (Content-Length가 없는 chunked 빈 바디는 첫 Read에서 EOF로 처리됩니다)
	if res.ContentLength == 0 {
		res.Header.Del("Content-Encoding")
		return res, nil
	}

	// gzip.Reader 초기화는 첫 Read까지 지연합니다.
	// chunked 응답이 첫 바디 바이트를 보내기 전이라도 헤더 수신 직후
	// RoundTrip이 반환되어 호출자가 헤더를 확인하거나 응답을 바로 닫을 수 있습니다.
	origBody := res.Body
	res.Body = &pooledReadCloser{
		body: origBody,
	}

	// 불필요한 응답 헤더를 제거합니다.
	res.Header.Del("Content-Encoding")
	res.Header.Del("Content-Length")

	return res, nil
}

// pooledReadCloser는 첫 Read 시점에 gzip.Reader를 초기화하는 ReadCloser입니다.
// 두 개의 뮤텍스로 동시성을 제어합니다:
//   - mu는 상태 필드(closed, initialized, err, bodyClosed)를 보호합니다.
//   - readSerial은 Read를 직렬화하여 gzip.Reader가 동시에 사용되지 않게 합니다.
type pooledReadCloser struct {
	body  io.ReadCloser
	gz    *gzip.Reader
	input *bufio.Reader

	// mu는 상태 필드(closed, initialized, err, bodyClosed)를 보호합니다.
	mu sync.Mutex
	// readSerial은 Read 호출을 직렬화합니다.
	// init과 gz.Read는 이 뮤텍스를 잡은 채 실행되므로 p.gz는 절대 동시에 사용되지 않습니다.
	readSerial sync.Mutex
	// closed는 Close가 호출되었는지 여부입니다.
	closed bool
	// initialized는 gz.Reset이 성공했는지 여부입니다.
	initialized bool
	// bodyClosed는 원본 응답 본문이 이미 닫혔는지 여부입니다 (이중 Close 방지).
	bodyClosed bool
	// err은 초기화 실패 시의 sticky 에러입니다 (빈 바디는 io.EOF).
	err error
}

// Read는 첫 호출에서 gzip.Reader를 초기화한 뒤 압축을 해제한 데이터를 반환합니다.
func (p *pooledReadCloser) Read(buf []byte) (int, error) {
	// readSerial을 잡은 채 init과 gz.Read를 수행하므로 p.gz는 한 번에
	// 하나의 고루틴만 사용합니다. Close도 readSerial을 기다리므로
	// Read 도중 gz가 풀에 반환되는 일이 없습니다.
	p.readSerial.Lock()
	defer p.readSerial.Unlock()

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return 0, errReadClosed
	}
	if p.err != nil {
		err := p.err
		p.mu.Unlock()
		return 0, err
	}
	p.mu.Unlock()

	// init과 gz.Read는 mu를 잡지 않고 readSerial만 잡은 채 실행합니다.
	var n int
	var err error
	if !p.initialized {
		if err = p.init(); err != nil {
			p.mu.Lock()
			p.err = err
			p.mu.Unlock()
			return 0, err
		}
	}
	n, err = p.gz.Read(buf)
	return n, err
}

// init은 gzip.Reader를 원본 응답 본문에 연결합니다.
// 빈 바디(EOF)는 정상적인 빈 응답으로 간주하여 io.EOF를 반환하고,
// 그 외 초기화 실패 시 원본 본문을 닫은 뒤 에러를 반환합니다.
func (p *pooledReadCloser) init() error {
	// bufio로 감싸 실제 데이터 존재 여부를 확인합니다.
	// (Peek은 첫 Read 시점에만 수행되므로 RoundTrip의 반환을 지연시키지 않습니다)
	p.input = inputPool.Get().(*bufio.Reader)
	bufReader := p.input
	bufReader.Reset(p.body)
	if _, err := bufReader.Peek(1); err != nil {
		if err == io.EOF {
			// 실제로 빈 바디인 경우 — 정상적인 빈 응답으로 처리합니다.
			return io.EOF
		}
		// 기타 에러는 원본 본문을 닫고 실패를 반환합니다.
		// (호출자가 이후 Close로 본문을 다시 닫아도 무해하도록 once-only로 닫습니다)
		_ = p.closeBody()
		return fmt.Errorf("응답 바디 확인 실패: %w", err)
	}

	if p.gz == nil {
		p.gz = gzPool.Get().(*gzip.Reader)
	}
	if err := p.gz.Reset(bufReader); err != nil {
		_ = p.closeBody()
		return fmt.Errorf("gzip reader 초기화 실패: %w", err)
	}
	p.mu.Lock()
	p.initialized = true
	p.mu.Unlock()
	return nil
}

// closeBody는 원본 응답 본문을 정확히 한 번만 닫습니다.
// init의 초기화 실패 경로와 Close 양쪽에서 호출될 수 있으므로,
// 이미 닫힌 경우 두 번째 닫기는 무시합니다.
func (p *pooledReadCloser) closeBody() error {
	p.mu.Lock()
	if p.bodyClosed {
		p.mu.Unlock()
		return nil
	}
	p.bodyClosed = true
	body := p.body
	p.mu.Unlock()
	return body.Close()
}

// Close는 gzip.Reader를 풀에 반환하고 원본 응답 본문을 닫습니다.
// std net/http와 동일하게 스트림 전체를 소진(drain)하지 않으므로
// 대용량/스트리밍 응답에서도 즉시 반환합니다.
//
// 순서가 중요합니다:
//  1. 먼저 원본 응답 본문을 닫아 네트워크 Read에 블로킹된 in-flight Read를
//     즉시 깨웁니다. 그래야 아래 readSerial 대기가 무한정 블로킹되지 않습니다.
//  2. readSerial을 획득해 in-flight Read가 끝날 때까지 기다립니다.
//     (본문이 이미 닫혔으므로 그 Read는 곧 반환됩니다)
//  3. gzip.Reader를 닫고 풀에 반환합니다. readSerial 덕분에 Read가
//     풀에 반환된 Reader를 사용하는 일은 없습니다.
func (p *pooledReadCloser) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.mu.Unlock()

	// STEP 1: 본문을 먼저 닫아 in-flight Read를 깨웁니다.
	p.closeBody()

	// STEP 2: in-flight Read가 끝날 때까지 기다립니다.
	// 본문이 이미 닫혀 있으므로 Read는 곧 반환되어 이 대기는 유한합니다.
	p.readSerial.Lock()
	if p.initialized {
		_ = p.gz.Close()
	}
	// Detach the source before either resource can be checked out again. Reset
	// also clears gzip header/error references while retaining inflater state.
	if p.input != nil {
		if p.initialized {
			p.input.Reset(resetGzipHeader{})
			_ = p.gz.Reset(p.input) // The fixed valid header always succeeds.
		} else if p.gz != nil {
			p.input.Reset(http.NoBody)
			_ = p.gz.Reset(p.input) // No active inflater; the empty source returns EOF.
		}
		p.input.Reset(nil)
	}
	gz, input := p.gz, p.input
	p.gz, p.input = nil, nil
	p.mu.Lock()
	p.body, p.err = nil, nil
	p.mu.Unlock()
	if gz != nil {
		gzPool.Put(gz)
	}
	if input != nil {
		inputPool.Put(input)
	}
	p.readSerial.Unlock()

	// 본문은 위 closeBody에서 정확히 한 번 닫았습니다.
	return nil
}

var (
	defaultHTTP2SendPingTimeout = 30 * time.Second
	defaultHTTP2PingTimeout     = 15 * time.Second
)

// D-11: gzipclient.New RoundTrip mutates request headers and leaves ContentLength at compressed length.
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
		if clonedTr.HTTP2 == nil {
			clonedTr.HTTP2 = &http.HTTP2Config{}
		}
		if clonedTr.HTTP2.SendPingTimeout == 0 {
			clonedTr.HTTP2.SendPingTimeout = defaultHTTP2SendPingTimeout
		}
		if clonedTr.HTTP2.PingTimeout == 0 {
			clonedTr.HTTP2.PingTimeout = defaultHTTP2PingTimeout
		}
		rt = clonedTr
	}

	// 기본 클라이언트를 복사하고 Transport만 교체합니다.
	client := *baseClient
	client.Transport = &gzipTransport{base: rt}
	return &client
}
