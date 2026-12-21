package subcmd

import (
	"strings"
	"testing"
)

func TestCappedBufferRetainsSmallOutput(t *testing.T) {
	b := &cappedBuffer{limit: 16}
	if _, err := b.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if b.String() != "hello" {
		t.Fatalf("String() = %q, want %q", b.String(), "hello")
	}
}

func TestCappedBufferTruncatesAndBoundsMemory(t *testing.T) {
	b := &cappedBuffer{limit: 8}
	if _, err := b.Write([]byte("123456")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte("7890abcdef")); err != nil {
		t.Fatal(err)
	}
	if len(b.buf) != 8 {
		t.Fatalf("retained = %d bytes, want 8", len(b.buf))
	}
	if !strings.HasPrefix(b.String(), "12345678") || !strings.Contains(b.String(), "truncated") {
		t.Fatalf("String() = %q, want truncated prefix", b.String())
	}
}

func TestCappedBufferWriteAlwaysReportsFullLength(t *testing.T) {
	// exec.Cmd requires Write to report len(p) even when discarding,
	// otherwise it surfaces io.ErrShortWrite.
	b := &cappedBuffer{limit: 1}
	n, err := b.Write([]byte("toolong"))
	if err != nil || n != len("toolong") {
		t.Fatalf("Write = (%d, %v), want (7, nil)", n, err)
	}
}
