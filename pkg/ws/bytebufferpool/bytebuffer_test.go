package bytebufferpool

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestByteBufferWriteOwnsInput(t *testing.T) {
	// Given
	b := ByteBuffer{B: []byte("prefix:")}
	src := []byte("payload")
	// When
	n, err := b.Write(src)
	src[0] = 'X'
	// Then
	if err != nil || n != 7 || string(b.B) != "prefix:payload" {
		t.Fatalf("Write: n=%d err=%v bytes=%q", n, err, b.B)
	}
}

func TestByteBufferSetOwnsInput(t *testing.T) {
	// Given
	b := ByteBuffer{B: make([]byte, 9, 32)}
	src := []byte("payload")
	// When
	b.Set(src)
	src[0] = 'X'
	// Then
	if string(b.B) != "payload" || cap(b.B) != 32 {
		t.Fatalf("Set: bytes=%q cap=%d; want payload, 32", b.B, cap(b.B))
	}
}

func TestByteBufferBytesAliasesStorage(t *testing.T) {
	// Given
	b := ByteBuffer{B: []byte("payload")}
	// When
	b.Bytes()[0] = 'P'
	// Then
	if string(b.B) != "Payload" {
		t.Fatalf("Bytes detached storage: %q", b.B)
	}
}

func TestByteBufferStringOwnsSnapshot(t *testing.T) {
	// Given
	b := ByteBuffer{B: []byte("payload")}
	// When
	snapshot := b.String()
	b.B[0] = 'X'
	// Then
	if snapshot != "payload" {
		t.Fatalf("String snapshot=%q; want payload", snapshot)
	}
}

func TestByteBufferResetRetainsStorage(t *testing.T) {
	// Given
	b := ByteBuffer{B: make([]byte, 7, 32)}
	copy(b.B, "payload")
	// When
	b.Reset()
	// Then
	if b.Len() != 0 || cap(b.B) != 32 || string(b.B[:7]) != "payload" {
		t.Fatalf("Reset: len=%d cap=%d; want empty with intact backing storage", b.Len(), cap(b.B))
	}
}

func TestByteBufferStringAndByteWrites(t *testing.T) {
	t.Run("append_string", func(t *testing.T) {
		// Given
		b := ByteBuffer{B: []byte("prefix:")}
		// When
		n, err := b.WriteString("payload")
		// Then
		if err != nil || n != 7 || b.String() != "prefix:payload" || b.Len() != 14 {
			t.Fatalf("WriteString: n=%d err=%v bytes=%q len=%d", n, err, b.B, b.Len())
		}
	})
	t.Run("append_byte", func(t *testing.T) {
		// Given
		b := ByteBuffer{B: []byte("prefix:")}
		// When
		err := b.WriteByte('x')
		// Then
		if err != nil || string(b.B) != "prefix:x" {
			t.Fatalf("WriteByte: err=%v bytes=%q", err, b.B)
		}
	})
	t.Run("replace_string", func(t *testing.T) {
		// Given
		b := ByteBuffer{B: make([]byte, 9, 32)}
		// When
		b.SetString("payload")
		// Then
		if string(b.B) != "payload" || cap(b.B) != 32 {
			t.Fatalf("SetString: bytes=%q cap=%d", b.B, cap(b.B))
		}
	})
}

func TestByteBufferReadFromAppends(t *testing.T) {
	for _, initial := range []string{"", "prefix:"} {
		// Given
		b := ByteBuffer{B: []byte(initial)}
		payload := strings.Repeat("x", 257)
		reader := iotest.DataErrReader(strings.NewReader(payload))
		// When
		n, err := b.ReadFrom(reader)
		// Then
		if err != nil || n != 257 || string(b.B) != initial+payload {
			t.Fatalf("ReadFrom: n=%d err=%v bytes=%q", n, err, b.B)
		}
	}
}

func TestByteBufferReadFromPreservesPartialError(t *testing.T) {
	// Given
	failure := errors.New("reader failure")
	b := ByteBuffer{B: []byte("prefix:")}
	reader := io.MultiReader(strings.NewReader("payload"), iotest.ErrReader(failure))
	// When
	n, err := b.ReadFrom(reader)
	// Then: exact identity is part of the inherited I/O contract.
	if err != failure || n != 7 || string(b.B) != "prefix:payload" {
		t.Fatalf("ReadFrom: n=%d err=%v bytes=%q", n, err, b.B)
	}
}

func TestByteBufferWriteToPreservesContent(t *testing.T) {
	// Given
	b := ByteBuffer{B: []byte("payload")}
	var dst bytes.Buffer
	// When
	n, err := b.WriteTo(&dst)
	// Then
	if err != nil || n != 7 || dst.String() != "payload" || string(b.B) != "payload" {
		t.Fatalf("WriteTo: n=%d err=%v dst=%q source=%q", n, err, dst.String(), b.B)
	}
}
