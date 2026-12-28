package bytesoracle

import (
	"bytes"
	"testing"
)

// What `mutates` is for: a buffer writes into the slice it was made from.
func TestBufferKeepsTheSlice(t *testing.T) {
	arr := []byte{1, 1}
	bytes.NewBuffer(arr[:0]).WriteByte(9)
	if arr[0] != 9 {
		t.Fatal("NewBuffer copied its argument")
	}
}

func TestBytesContracts(t *testing.T) {
	// assume func bytes.NewBufferString(s string) *bytes.Buffer
	//   ensures result != nil
	if b := bytes.NewBufferString("hi"); b == nil {
		t.Fatal("NewBufferString nil")
	}

	b := bytes.NewBufferString("hi")
	// assume func (b *bytes.Buffer) Grow(n int)
	//   mutates
	//   ensures true
	if func() bool { b.Grow(16); return false }() {
		t.Fatal("unreachable")
	}
	// assume func (b *bytes.Buffer) WriteString(s string) (int, error)
	//   mutates
	//   ensures result0 == len(s) && result1 == nil
	if n, err := b.WriteString("!"); n != 1 || err != nil {
		t.Fatal("WriteString mismatch")
	}
	// assume func (b *bytes.Buffer) WriteByte(c byte) error
	//   mutates
	//   ensures result == nil
	if err := b.WriteByte('?'); err != nil {
		t.Fatal("WriteByte err")
	}
	// assume func (b *bytes.Buffer) WriteRune(r rune) (int, error)
	//   mutates
	//   ensures result0 >= 1 && result1 == nil
	if n, err := b.WriteRune('é'); n < 1 || err != nil {
		t.Fatal("WriteRune mismatch")
	}
	// assume func (b *bytes.Buffer) Len() int
	//   ensures result >= 0
	if b.Len() < 0 {
		t.Fatal("Len negative")
	}
	// assume func (b *bytes.Buffer) String() string
	//   ensures len(result) >= 0
	if len(b.String()) < 0 {
		t.Fatal("String negative")
	}
	// assume func (b *bytes.Buffer) Reset()
	//   ensures true
	if func() bool { b.Reset(); return false }() {
		t.Fatal("unreachable")
	}

	a, c := []byte("abc"), []byte("ab")
	// assume func bytes.Equal(a []byte, b []byte) bool
	//   ensures true
	if bytes.Equal(a, c) && false {
		t.Fatal("unreachable")
	}
	// assume func bytes.Compare(a []byte, b []byte) int
	//   ensures result == -1 || result == 0 || result == 1
	if cmp := bytes.Compare(a, c); cmp != -1 && cmp != 0 && cmp != 1 {
		t.Fatalf("Compare = %d", cmp)
	}
	// assume func bytes.Contains(b []byte, subslice []byte) bool
	//   ensures true
	if bytes.Contains(a, c) && false {
		t.Fatal("unreachable")
	}
	// assume func bytes.HasPrefix(s []byte, prefix []byte) bool
	//   ensures true
	if bytes.HasPrefix(a, c) && false {
		t.Fatal("unreachable")
	}
	// assume func bytes.HasSuffix(s []byte, suffix []byte) bool
	//   ensures true
	if bytes.HasSuffix(a, c) && false {
		t.Fatal("unreachable")
	}
}
