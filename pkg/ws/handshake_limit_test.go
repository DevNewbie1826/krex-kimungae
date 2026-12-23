package ws

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

type chunkedConn struct {
	net.Conn
	chunks [][]byte
}

func (c *chunkedConn) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[0])
	c.chunks[0] = c.chunks[0][n:]
	if len(c.chunks[0]) == 0 {
		c.chunks = c.chunks[1:]
	}
	return n, nil
}

func TestHandshakeLimitConnAcceptsHeaderAtLimitAcrossSplitReads(t *testing.T) {
	const limit = 32
	endings := []string{"\r\n\r\n", "\n\n", "\n\r\n"}
	for _, ending := range endings {
		header := strings.Repeat("a", limit-len(ending)) + ending
		for _, split := range []int{1, 5, limit - len(ending), limit - 2, limit - 1} {
			if split <= 0 || split >= len(header) {
				continue
			}
			c := &handshakeLimitConn{
				Conn:  &chunkedConn{chunks: [][]byte{[]byte(header[:split]), []byte(header[split:])}},
				limit: limit,
			}
			got, err := io.ReadAll(c)
			if err != nil {
				t.Fatalf("ending %q split %d: ReadAll() error = %v", ending, split, err)
			}
			if string(got) != header {
				t.Fatalf("ending %q split %d: got %q, want %q", ending, split, got, header)
			}
		}
	}
}

func TestHandshakeLimitConnRejectsHeaderPastLimit(t *testing.T) {
	const limit = 32
	cases := []struct {
		name   string
		chunks [][]byte
	}{
		{
			name:   "terminator after limit",
			chunks: [][]byte{[]byte(strings.Repeat("a", limit+1-len("\r\n\r\n")) + "\r\n\r\n")},
		},
		{
			name:   "no terminator",
			chunks: [][]byte{[]byte(strings.Repeat("a", limit+1))},
		},
		{
			name:   "terminator completed one byte past limit",
			chunks: [][]byte{[]byte(strings.Repeat("a", limit-len("\r\n\r\n")+1) + "\r\n\r"), []byte("\n")},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &handshakeLimitConn{Conn: &chunkedConn{chunks: tc.chunks}, limit: limit}
			got, err := io.ReadAll(c)
			if !errors.Is(err, errHandshakeResponseHeaderTooLarge) {
				t.Fatalf("ReadAll() error = %v, want %v", err, errHandshakeResponseHeaderTooLarge)
			}
			if len(got) != 0 {
				t.Fatalf("ReadAll() returned %d bytes, want none", len(got))
			}
			if strings.Contains(err.Error(), "aaaa") {
				t.Fatalf("error %q leaks response header content", err)
			}
		})
	}
}

func TestHandshakeLimitConnStopsCountingAfterHeader(t *testing.T) {
	const limit = 16
	header := "A\r\n\r\n"
	payload := strings.Repeat("p", 4*limit)
	stream := header + payload
	c := &handshakeLimitConn{
		Conn: &chunkedConn{chunks: [][]byte{
			[]byte(stream[:3]),
			[]byte(stream[3:6]),
			[]byte(stream[6:]),
		}},
		limit: limit,
	}
	got, err := io.ReadAll(c)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(got) != stream {
		t.Fatalf("got %q, want %q", got, stream)
	}
}
