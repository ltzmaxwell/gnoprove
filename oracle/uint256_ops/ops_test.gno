package uint256opsoracle

import (
	"testing"

	"gno.land/p/onbloc/uint256/v0"
)

func TestUint256OpsContracts(t *testing.T) {
	// assume func uint256.Zero() *uint256.Uint
	//   ensures result != nil && acc(result.arr)
	if z0 := uint256.Zero(); z0 == nil || !z0.IsZero() {
		t.Fatal("Zero returned nil or non-zero")
	}
	// assume func uint256.NewUint(val uint64) *uint256.Uint
	//   ensures result != nil && acc(result.arr)
	if a := uint256.NewUint(42); a == nil {
		t.Fatal("NewUint returned nil")
	}
	// assume func uint256.FromDecimal(decimal string) (*uint256.Uint, error)
	//   ensures result1 == nil ==> result0 != nil && acc(result0.arr)
	if a, err := uint256.FromDecimal("12345"); err == nil && a == nil {
		t.Fatal("FromDecimal returned nil without error")
	}
	a := uint256.NewUint(10)
	b := uint256.NewUint(3)
	z := uint256.NewUint(0)
	m := uint256.NewUint(0)

	// assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Set(a); r != z {
		t.Fatal("Set did not return receiver")
	}
	before := *z
	// assume func (z *uint256.Uint) SetUint64(x uint64) *uint256.Uint
	//   requires z != nil && acc(z.arr)
	//   ensures  acc(z.arr) && result == z
	if r := z.SetUint64(7); r != z || *z == before {
		t.Fatal("SetUint64 did not mutate receiver in place")
	}
	// assume func (z *uint256.Uint) Clear() *uint256.Uint
	//   requires z != nil && acc(z.arr)
	//   ensures  acc(z.arr) && result == z
	if r := z.Clear(); r != z {
		t.Fatal("Clear did not return receiver")
	}
	// assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Add(a, b); r != z {
		t.Fatal("Add did not return receiver")
	}
	// assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Sub(a, b); r != z {
		t.Fatal("Sub did not return receiver")
	}
	// assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Mul(a, b); r != z {
		t.Fatal("Mul did not return receiver")
	}
	// assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Div(a, b); r != z {
		t.Fatal("Div did not return receiver")
	}
	// assume func (z *uint256.Uint) DivMod(x *uint256.Uint, y *uint256.Uint, m *uint256.Uint) (*uint256.Uint, *uint256.Uint)
	//   requires z != nil && acc(z.arr) && x != nil && y != nil && m != nil && (m != z ==> acc(m.arr))
	//   ensures  acc(z.arr) && (m != z ==> acc(m.arr)) && result0 == z && result1 == m
	if q, rem := z.DivMod(a, b, m); q != z || rem != m {
		t.Fatal("DivMod did not return receivers")
	}
	// assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result0 == z
	if r, _ := z.AddOverflow(a, b); r != z {
		t.Fatal("AddOverflow did not return receiver")
	}
	// assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result0 == z
	if r, _ := z.SubOverflow(a, b); r != z {
		t.Fatal("SubOverflow did not return receiver")
	}
	// assume func (z *uint256.Uint) Neg(x *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Neg(a); r != z {
		t.Fatal("Neg did not return receiver")
	}
	// assume func (z *uint256.Uint) Not(x *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Not(a); r != z {
		t.Fatal("Not did not return receiver")
	}
	// assume func (z *uint256.Uint) And(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.And(a, b); r != z {
		t.Fatal("And did not return receiver")
	}
	// assume func (z *uint256.Uint) Or(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Or(a, b); r != z {
		t.Fatal("Or did not return receiver")
	}
	// assume func (z *uint256.Uint) Xor(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil && y != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Xor(a, b); r != z {
		t.Fatal("Xor did not return receiver")
	}
	// assume func (z *uint256.Uint) Rsh(x *uint256.Uint, n uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Rsh(a, 1); r != z {
		t.Fatal("Rsh did not return receiver")
	}
	// assume func (z *uint256.Uint) Lsh(x *uint256.Uint, n uint) *uint256.Uint
	//   requires z != nil && acc(z.arr) && x != nil
	//   ensures  acc(z.arr) && result == z
	if r := z.Lsh(a, 1); r != z {
		t.Fatal("Lsh did not return receiver")
	}
	// assume func (z *uint256.Uint) IsZero() bool
	//   requires z != nil
	//   ensures  true
	if z.IsZero() && false {
		t.Fatal("unreachable")
	}
	// assume func (z *uint256.Uint) Eq(x *uint256.Uint) bool
	//   requires z != nil && x != nil
	//   ensures  true
	if a.Eq(b) && false {
		t.Fatal("unreachable")
	}
	// assume func (z *uint256.Uint) Gt(x *uint256.Uint) bool
	//   requires z != nil && x != nil
	//   ensures  true
	if a.Gt(b) && false {
		t.Fatal("unreachable")
	}
	// assume func (z *uint256.Uint) Cmp(x *uint256.Uint) int
	//   requires z != nil && x != nil
	//   ensures  result == -1 || result == 0 || result == 1
	if c := a.Cmp(b); c != -1 && c != 0 && c != 1 {
		t.Fatalf("Cmp out of range: %d", c)
	}
	// assume func (z *uint256.Uint) Uint64() uint64
	//   requires z != nil
	//   ensures  0 <= result
	if u := a.Uint64(); u != 10 {
		t.Fatalf("Uint64 mismatch: %d", u)
	}
	// assume func (z *uint256.Uint) BitLen() int
	//   requires z != nil
	//   ensures  0 <= result && result <= 256
	if bl := a.BitLen(); bl < 0 || bl > 256 {
		t.Fatalf("BitLen out of range: %d", bl)
	}
	// assume func (z *uint256.Uint) Dec() string
	//   requires z != nil
	//   ensures  len(result) >= 1
	if s := a.Dec(); len(s) < 1 {
		t.Fatalf("Dec empty: %q", s)
	}
}
