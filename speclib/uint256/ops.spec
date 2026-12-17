// Operational contracts for gno.land/p/onbloc/uint256/v0 (used by libraries
// like p/onbloc/int256/v0 that embed uint256.Uint by value and call its
// arithmetic, bitwise, comparison, and conversion methods).
// Every clause is restated in oracle/uint256_ops and run on the real GnoVM.

assume func uint256.Zero() *uint256.Uint
  ensures result != nil && acc(result.arr)

assume func uint256.NewUint(val uint64) *uint256.Uint
  ensures result != nil && acc(result.arr)

assume func uint256.FromDecimal(decimal string) (*uint256.Uint, error)
  ensures result1 == nil ==> result0 != nil && acc(result0.arr)

assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) SetUint64(x uint64) *uint256.Uint
  requires z != nil && acc(z.arr)
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Clear() *uint256.Uint
  requires z != nil && acc(z.arr)
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) DivMod(x *uint256.Uint, y *uint256.Uint, m *uint256.Uint) (*uint256.Uint, *uint256.Uint)
  requires z != nil && acc(z.arr) && x != nil && y != nil && m != nil && (m != z ==> acc(m.arr))
  ensures  acc(z.arr) && (m != z ==> acc(m.arr)) && result0 == z && result1 == m

assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result0 == z

assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result0 == z

assume func (z *uint256.Uint) Neg(x *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Not(x *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) And(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Or(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Xor(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil && y != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Rsh(x *uint256.Uint, n uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) Lsh(x *uint256.Uint, n uint) *uint256.Uint
  requires z != nil && acc(z.arr) && x != nil
  ensures  acc(z.arr) && result == z

assume func (z *uint256.Uint) IsZero() bool
  requires z != nil
  ensures  true

assume func (z *uint256.Uint) Eq(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  true

assume func (z *uint256.Uint) Gt(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  true

assume func (z *uint256.Uint) Cmp(x *uint256.Uint) int
  requires z != nil && x != nil
  ensures  result == -1 || result == 0 || result == 1

assume func (z *uint256.Uint) Uint64() uint64
  requires z != nil
  ensures  0 <= result

assume func (z *uint256.Uint) BitLen() int
  requires z != nil
  ensures  0 <= result && result <= 256

assume func (z *uint256.Uint) Dec() string
  requires z != nil
  ensures  len(result) >= 1
