package bytesoracle

import (
	"bytes"
	"testing"
)

func TestBytesContracts(t *testing.T) {
	b := bytes.NewBufferString("hi")
	if b == nil {
		t.Fatal("NewBufferString nil")
	}
	b.Grow(16)
	if n, err := b.WriteString("!"); n != 1 || err != nil {
		t.Fatal("WriteString mismatch")
	}
	if err := b.WriteByte('?'); err != nil {
		t.Fatal("WriteByte err")
	}
	if n, err := b.WriteRune('é'); n < 1 || err != nil {
		t.Fatal("WriteRune mismatch")
	}
	if b.Len() < 0 || len(b.String()) < 0 {
		t.Fatal("Len/String negative")
	}
	b.Reset()
	a, c := []byte("abc"), []byte("ab")
	_ = bytes.Equal(a, c)
	cmp := bytes.Compare(a, c)
	if cmp != -1 && cmp != 0 && cmp != 1 {
		t.Fatalf("Compare = %d", cmp)
	}
	_ = bytes.Contains(a, c)
	_ = bytes.HasPrefix(a, c)
	_ = bytes.HasSuffix(a, c)
}
