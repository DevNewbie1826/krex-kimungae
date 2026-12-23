package ws

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/lxzan/gws"
)

const maxHandshakeResponseHeaderBytes = 1 << 20

var errHandshakeResponseHeaderTooLarge = fmt.Errorf(
	"websocket handshake response header exceeds %d bytes",
	maxHandshakeResponseHeaderBytes,
)

// newGWSClient dials the server and hands the connection to gws with a limit
// on the plaintext HTTP response header read during the handshake. The limit
// wrapper sits above TLS so it counts decrypted header bytes on wss too.
func newGWSClient(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error) {
	if option == nil {
		option = &gws.ClientOption{}
	}

	u, err := url.Parse(option.Addr)
	if err != nil {
		return nil, nil, err
	}
	if u.Scheme != "ws" && u.Scheme != "wss" {
		return nil, nil, gws.ErrUnsupportedProtocol
	}

	tlsEnabled := u.Scheme == "wss"
	newDialer := option.NewDialer
	if newDialer == nil {
		newDialer = func() (gws.Dialer, error) {
			return &net.Dialer{Timeout: 5 * time.Second}, nil
		}
	}
	dialer, err := newDialer()
	if err != nil {
		return nil, nil, err
	}
	conn, err := dialer.Dial("tcp", handshakeAddr(u, tlsEnabled))
	if err != nil {
		return nil, nil, err
	}

	if tlsEnabled {
		if option.TlsConfig == nil {
			option.TlsConfig = &tls.Config{}
		}
		if option.TlsConfig.ServerName == "" {
			option.TlsConfig.ServerName = u.Hostname()
		}
		conn = tls.Client(conn, option.TlsConfig)
	}

	return gws.NewClientFromConn(handler, option, newHandshakeLimitConn(conn))
}

func handshakeAddr(u *url.URL, tlsEnabled bool) string {
	port := u.Port()
	if port == "" {
		if tlsEnabled {
			port = "443"
		} else {
			port = "80"
		}
	}
	hostname := u.Hostname()
	if hostname == "" {
		hostname = "127.0.0.1"
	}
	if ip := net.ParseIP(hostname); ip != nil && ip.To4() == nil {
		hostname = "[" + hostname + "]"
	}
	return hostname + ":" + port
}

// handshakeLimitConn caps the bytes of the HTTP response header during the
// WebSocket handshake. Once the header terminator is seen, counting stops and
// reads are forwarded unchanged so later frames are not limited.
type handshakeLimitConn struct {
	net.Conn
	limit       int
	count       int
	sawLF       bool
	sawLFCR     bool
	headerEnded bool
}

func newHandshakeLimitConn(conn net.Conn) *handshakeLimitConn {
	return &handshakeLimitConn{Conn: conn, limit: maxHandshakeResponseHeaderBytes}
}

func (c *handshakeLimitConn) Read(p []byte) (int, error) {
	if c.headerEnded {
		return c.Conn.Read(p)
	}
	if c.count >= c.limit {
		return 0, errHandshakeResponseHeaderTooLarge
	}

	n, err := c.Conn.Read(p)
	if n == 0 {
		return 0, err
	}

	if end := c.scanHeaderEnd(p[:n]); end >= 0 {
		if c.count+end > c.limit {
			c.count = c.limit
			return 0, errHandshakeResponseHeaderTooLarge
		}
		c.headerEnded = true
		return n, err
	}

	c.count += n
	if c.count >= c.limit {
		return 0, errHandshakeResponseHeaderTooLarge
	}
	return n, err
}

func (c *handshakeLimitConn) scanHeaderEnd(p []byte) int {
	for i, b := range p {
		switch {
		case c.sawLFCR:
			c.sawLFCR = false
			if b == '\n' {
				return i + 1
			}
		case c.sawLF:
			if b == '\n' {
				return i + 1
			}
			c.sawLF = false
			if b == '\r' {
				c.sawLFCR = true
			}
		default:
			if b == '\n' {
				c.sawLF = true
			}
		}
	}
	return -1
}
