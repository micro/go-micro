package grpc

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

func TestDecodePartialReads(t *testing.T) {
	payload := []byte("hello micro grpc frame payload")
	var wire bytes.Buffer
	if err := encode(1, payload, &wire); err != nil {
		t.Fatalf("encode failed: %v", err)
	}

	cf, got, err := decode(iotest.OneByteReader(bytes.NewReader(wire.Bytes())))
	if err != nil {
		t.Fatalf("decode from OneByteReader failed: %v", err)
	}
	if cf != 1 {
		t.Fatalf("compression flag = %d, want 1", cf)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %q, want %q", got, payload)
	}
}

func TestDecodeTruncatedFrame(t *testing.T) {
	t.Run("truncated header", func(t *testing.T) {
		_, _, err := decode(bytes.NewReader([]byte{0x00, 0x00, 0x00}))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
		}
	})

	t.Run("truncated payload", func(t *testing.T) {
		// Header declares 10 bytes, only 3 follow.
		wire := []byte{0x00, 0x00, 0x00, 0x00, 0x0a, 'a', 'b', 'c'}
		_, _, err := decode(bytes.NewReader(wire))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
		}
	})
}
