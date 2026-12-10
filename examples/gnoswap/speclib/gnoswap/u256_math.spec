// Sound separation-logic + algebraic contracts for gno.land/p/gnoswap/uint256/v1
// and gno.land/p/gnoswap/int256/v1.
//
// Each *uint256.Uint / *int256.Int carries an opaque ownership predicate U256(u) / I256(x).
// Pure value functions uval(u) and ival(x) require acc(U256(u), wildcard) / acc(I256(x), wildcard),
// and in-place mutators (Add, Sub, Mul, Div, Lsh, Neg, ...) require exclusive write
// permission acc(U256(z)) / acc(I256(z)), so in-place mutations are always tracked soundly.
//
// Read-only method arguments take a small concrete fraction (1/1024) rather than wildcard
// so Silicon's MoreCompleteExhale (--exhaleMode 1) resolves matching chunks in O(1) without
// exponential heap splitting across many live U256 values.

predicate U256(u *uint256.Uint)
predicate I256(x *int256.Int)

pure func uval(u *uint256.Uint) int
  requires acc(U256(u), wildcard)
  ensures  result >= 0

pure func ival(x *int256.Int) int
  requires acc(I256(x), wildcard)

assume func uint256.Zero() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 0

assume func uint256.NewUint(val uint64) *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == val

assume func uint256.MulDiv(x *uint256.Uint, y *uint256.Uint, denominator *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil && denominator != nil
  requires acc(U256(x), 1/1024) && acc(U256(y), 1/1024) && acc(U256(denominator), 1/1024)
  requires uval(denominator) > 0
  ensures  result != nil && acc(U256(result)) && uval(result) == (old(uval(x)) * old(uval(y))) / old(uval(denominator))

assume func uint256.MulDivRoundingUp(x *uint256.Uint, y *uint256.Uint, denominator *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil && denominator != nil
  requires acc(U256(x), 1/1024) && acc(U256(y), 1/1024) && acc(U256(denominator), 1/1024)
  requires uval(denominator) > 0
  ensures  result != nil && acc(U256(result))
  ensures  uval(result) * old(uval(denominator)) >= old(uval(x)) * old(uval(y))
  ensures  (uval(result) - 1) * old(uval(denominator)) < old(uval(x)) * old(uval(y))

assume func uint256.DivRoundingUp(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil
  requires acc(U256(x), 1/1024) && acc(U256(y), 1/1024)
  requires uval(y) > 0
  ensures  result != nil && acc(U256(result))
  ensures  uval(result) * old(uval(y)) >= old(uval(x))
  ensures  (uval(result) - 1) * old(uval(y)) < old(uval(x))

assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024)) && (y != z ==> acc(U256(y), 1/1024))
  ensures  result == z && acc(U256(z))
  ensures  uval(z) >= old(uval(x)) ==> uval(z) == old(uval(x)) + old(uval(y))
  ensures  old(uval(x)) + old(uval(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> uval(z) == old(uval(x)) + old(uval(y))

assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires z != nil && x != nil && y != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024)) && (y != z ==> acc(U256(y), 1/1024))
  ensures  result0 == z && acc(U256(z))
  ensures  !result1 ==> uval(z) == old(uval(x)) + old(uval(y))

assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024)) && (y != z ==> acc(U256(y), 1/1024))
  ensures  result == z && acc(U256(z))

assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024)) && (y != z ==> acc(U256(y), 1/1024))
  ensures  result == z && acc(U256(z))
  ensures  old(uval(y)) > 0 ==> uval(z) == old(uval(x)) / old(uval(y))

assume func (z *uint256.Uint) Lsh(x *uint256.Uint, n uint) *uint256.Uint
  requires z != nil && x != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024))
  ensures  result == z && acc(U256(z))
  ensures  n == 96 && 0 <= old(uval(x)) && old(uval(x)) <= 340282366920938463463374607431768211455 ==> uval(z) == old(uval(x)) * 79228162514264337593543950336

assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  requires acc(U256(z)) && (x != z ==> acc(U256(x), 1/1024)) && (y != z ==> acc(U256(y), 1/1024))
  ensures  result == z && acc(U256(z))
  ensures  old(uval(x)) >= old(uval(y)) ==> uval(z) == old(uval(x)) - old(uval(y))
  ensures  old(uval(x)) < old(uval(y)) ==> uval(z) >= old(uval(x))

assume pure func (z *uint256.Uint) ToString() string
  requires z != nil && acc(U256(z), wildcard)
  ensures  len(result) >= 0

assume pure func (z *uint256.Uint) IsZero() bool
  requires z != nil && acc(U256(z), wildcard)
  ensures  result == (uval(z) == 0)

assume pure func (z *uint256.Uint) Eq(x *uint256.Uint) bool
  requires z != nil && x != nil && acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (uval(z) == uval(x))

assume pure func (z *uint256.Uint) Lt(x *uint256.Uint) bool
  requires z != nil && x != nil && acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (uval(z) < uval(x))

assume pure func (z *uint256.Uint) Lte(x *uint256.Uint) bool
  requires z != nil && x != nil && acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (uval(z) <= uval(x))

assume pure func (z *uint256.Uint) Gt(x *uint256.Uint) bool
  requires z != nil && x != nil && acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (uval(z) > uval(x))

assume pure func (z *uint256.Uint) Gte(x *uint256.Uint) bool
  requires z != nil && x != nil && acc(U256(z), wildcard) && acc(U256(x), wildcard)
  ensures  result == (uval(z) >= uval(x))

assume func (z *uint256.Uint) Uint64WithOverflow() (uint64, bool)
  requires z != nil && acc(U256(z), 1/1024)
  ensures  !result1 ==> result0 == old(uval(z)) && 0 <= result0 && result0 <= 18446744073709551615

assume func int256.Zero() *int256.Int
  ensures result != nil && acc(I256(result)) && ival(result) == 0

assume func int256.NewInt(x int64) *int256.Int
  ensures result != nil && acc(I256(result)) && ival(result) == x

assume func int256.MustFromDecimal(s string) *int256.Int
  ensures result != nil && acc(I256(result))
  ensures s == "170141183460469231731687303715884105727" ==> ival(result) == 170141183460469231731687303715884105727

assume func int256.FromUint256(u *uint256.Uint) *int256.Int
  requires u != nil && acc(U256(u), 1/1024)
  ensures  result != nil && acc(I256(result)) && ival(result) == old(uval(u))

assume pure func (z *int256.Int) IsNeg() bool
  requires z != nil && acc(I256(z), wildcard)
  ensures  result == (ival(z) < 0)

assume func (z *int256.Int) Abs() *uint256.Uint
  requires z != nil && acc(I256(z), 1/1024)
  ensures  result != nil && acc(U256(result))
  ensures  old(ival(z)) >= 0 ==> uval(result) == old(ival(z))
  ensures  old(ival(z)) < 0 ==> uval(result) == -old(ival(z))

assume func (z *int256.Int) MulOverflow(x *int256.Int, y *int256.Int) (*int256.Int, bool)
  requires z != nil && x != nil && y != nil
  requires acc(I256(z)) && (x != z ==> acc(I256(x), 1/1024)) && (y != z ==> acc(I256(y), 1/1024))
  ensures  result0 == z && acc(I256(z))
  ensures  !result1 ==> ival(z) == old(ival(x)) * old(ival(y))

assume func (z *int256.Int) Div(x *int256.Int, y *int256.Int) *int256.Int
  requires z != nil && x != nil && y != nil
  requires acc(I256(z)) && (x != z ==> acc(I256(x), 1/1024)) && (y != z ==> acc(I256(y), 1/1024))
  ensures  result == z && acc(I256(z))
  ensures  old(ival(y)) != 0
  ensures  !(old(ival(x)) == -57896044618658097711785492504343953926634992332820282019728792003956564819968 && old(ival(y)) == -1) ==> ival(z) == old(ival(x)) / old(ival(y))

assume pure func (z *int256.Int) IsInt64() bool
  requires z != nil && acc(I256(z), wildcard)
  ensures  result == (-9223372036854775808 <= ival(z) && ival(z) <= 9223372036854775807)

assume func (z *int256.Int) Int64() int64
  requires z != nil && acc(I256(z), 1/1024) && -9223372036854775808 <= ival(z) && ival(z) <= 9223372036854775807
  ensures  result == old(ival(z))

assume pure func (z *int256.Int) Gt(x *int256.Int) bool
  requires z != nil && x != nil && acc(I256(z), wildcard) && acc(I256(x), wildcard)
  ensures  result == (ival(z) > ival(x))

assume pure func (z *int256.Int) Lt(x *int256.Int) bool
  requires z != nil && x != nil && acc(I256(z), wildcard) && acc(I256(x), wildcard)
  ensures  result == (ival(z) < ival(x))

assume pure func (z *int256.Int) ToString() string
  requires z != nil && acc(I256(z), wildcard)
  ensures  len(result) >= 0

assume func (z *int256.Int) Neg(x *int256.Int) *int256.Int
  requires z != nil && x != nil
  requires acc(I256(z)) && (x != z ==> acc(I256(x), 1/1024))
  ensures  result == z && acc(I256(z))
  ensures  old(ival(x)) > -57896044618658097711785492504343953926634992332820282019728792003956564819968 ==> ival(z) == -old(ival(x))
