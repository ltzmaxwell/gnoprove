// Algebraic model of gno.land/p/onbloc/uint256 for DeFi realms.
// Models each *uint256.Uint as an owned opaque object U256(u) with exact
// mathematical value u256(u) in [0, 2^256 - 1]. Checked operations
// (AddOverflow, SubOverflow, MulOverflow) establish exact arithmetic when the
// overflow flag is false; Div and Mod match onbloc/uint256's zero-on-div-by-0
// semantics.

// The opaque ownership predicate for a *uint256.Uint.
predicate U256(u *uint256.Uint)

// The exact non-negative 256-bit integer value of u.
pure func u256(u *uint256.Uint) int
  requires acc(U256(u), wildcard)
  ensures  0 <= result && result <= 115792089237316195423570985008687907853269984665640564039457584007913129639935

// Constructors.
assume func uint256.Zero() *uint256.Uint
  ensures result != nil && acc(U256(result)) && u256(result) == 0

assume func uint256.One() *uint256.Uint
  ensures result != nil && acc(U256(result)) && u256(result) == 1

assume func uint256.NewUint(val uint64) *uint256.Uint
  ensures result != nil && acc(U256(result)) && u256(result) == val

assume func (z *uint256.Uint) Clone() *uint256.Uint
  requires acc(U256(z), wildcard)
  ensures  acc(U256(z), wildcard) && result != nil && acc(U256(result)) && u256(result) == u256(z) && u256(z) == old(u256(z))

// Comparisons and conversions.
assume pure func (z *uint256.Uint) IsZero() bool
  requires acc(U256(z), wildcard)
  ensures  result == (u256(z) == 0)

assume pure func (z *uint256.Uint) Eq(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) == u256(x))

assume pure func (z *uint256.Uint) Neq(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) != u256(x))

assume pure func (z *uint256.Uint) Lt(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) < u256(x))

assume pure func (z *uint256.Uint) Lte(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) <= u256(x))

assume pure func (z *uint256.Uint) Gt(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) > u256(x))

assume pure func (z *uint256.Uint) Gte(x *uint256.Uint) bool
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (u256(z) >= u256(x))

assume pure func (z *uint256.Uint) Cmp(x *uint256.Uint) int
  requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  (u256(z) < u256(x) ==> result == -1) && (u256(z) == u256(x) ==> result == 0) && (u256(z) > u256(x) ==> result == 1)

assume pure func (z *uint256.Uint) Uint64() uint64
  requires acc(U256(z), wildcard)
  ensures  0 <= result && (u256(z) <= 18446744073709551615 ==> result == u256(z))

// Mutating assignment and arithmetic (guarded when z aliases x or y).
assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && u256(z) == old(u256(x)) && (z != x ==> u256(x) == old(u256(x)))

assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  result1 == (old(u256(x)) + old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
  ensures  !result1 ==> u256(z) == old(u256(x)) + old(u256(y))

assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  result1 == (old(u256(x)) < old(u256(y)))
  ensures  !result1 ==> u256(z) == old(u256(x)) - old(u256(y))

assume func (z *uint256.Uint) MulOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  result1 == (old(u256(x)) * old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
  ensures  !result1 ==> u256(z) == old(u256(x)) * old(u256(y))

assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  old(u256(x)) + old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) + old(u256(y))

assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  old(u256(x)) >= old(u256(y)) ==> u256(z) == old(u256(x)) - old(u256(y))

assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  old(u256(x)) * old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) * old(u256(y))

assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) / old(u256(y)))

assume func (z *uint256.Uint) Mod(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
  ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
  ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) % old(u256(y)))
