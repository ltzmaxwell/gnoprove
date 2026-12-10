// Algebraic value-level contracts for gno.land/p/gnoswap/uint256/v1 and
// gno.land/p/gnoswap/int256/v1 (abstracting 4x64-bit limb arithmetic into
// exact mathematical integers for Viper/Silicon verification).

pure func uval(u *uint256.Uint) int
pure func ival(x *int256.Int) int

assume func uint256.Zero() *uint256.Uint
  ensures result != nil && uval(result) == 0

assume func uint256.NewUint(val uint64) *uint256.Uint
  ensures result != nil && uval(result) == val

assume func uint256.MulDiv(x *uint256.Uint, y *uint256.Uint, denominator *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil && denominator != nil && uval(denominator) > 0
  ensures  result != nil && uval(result) >= 0 && uval(result) == (uval(x) * uval(y)) / uval(denominator)

assume func uint256.MulDivRoundingUp(x *uint256.Uint, y *uint256.Uint, denominator *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil && denominator != nil && uval(denominator) > 0
  ensures  result != nil && uval(result) >= 0
  ensures  uval(result) * uval(denominator) >= uval(x) * uval(y)
  ensures  (uval(result) - 1) * uval(denominator) < uval(x) * uval(y)

assume func uint256.DivRoundingUp(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires x != nil && y != nil && uval(y) > 0
  ensures  result != nil && uval(result) >= 0
  ensures  uval(result) * uval(y) >= uval(x)
  ensures  (uval(result) - 1) * uval(y) < uval(x)

assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  ensures  result != nil && uval(result) >= 0
  ensures  uval(result) >= uval(x) ==> uval(result) == uval(x) + uval(y)

assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
  requires z != nil && x != nil && y != nil
  ensures  result0 != nil && uval(result0) >= 0
  ensures  !result1 ==> uval(result0) == uval(x) + uval(y)

assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  ensures  result != nil && uval(result) >= 0

assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  ensures  result != nil && uval(result) >= 0
  ensures  uval(y) > 0 ==> uval(result) == uval(x) / uval(y)

assume func (z *uint256.Uint) Lsh(x *uint256.Uint, n uint) *uint256.Uint
  requires z != nil && x != nil
  ensures  result != nil && uval(result) >= 0
  ensures  n == 96 && 0 <= uval(x) && uval(x) <= 340282366920938463463374607431768211455 ==> uval(result) == uval(x) * 79228162514264337593543950336

assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
  requires z != nil && x != nil && y != nil
  ensures  result != nil && uval(result) >= 0
  ensures  uval(x) >= uval(y) ==> uval(result) == uval(x) - uval(y)
  ensures  uval(x) < uval(y) ==> uval(result) >= uval(x)

assume pure func (z *uint256.Uint) ToString() string
  requires z != nil
  ensures  len(result) >= 0

assume pure func (z *uint256.Uint) IsZero() bool
  requires z != nil
  ensures  result == (uval(z) == 0)

assume pure func (z *uint256.Uint) Eq(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  result == (uval(z) == uval(x))

assume pure func (z *uint256.Uint) Lt(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  result == (uval(z) < uval(x))

assume pure func (z *uint256.Uint) Lte(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  result == (uval(z) <= uval(x))

assume pure func (z *uint256.Uint) Gt(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  result == (uval(z) > uval(x))

assume pure func (z *uint256.Uint) Gte(x *uint256.Uint) bool
  requires z != nil && x != nil
  ensures  result == (uval(z) >= uval(x))

assume func (z *uint256.Uint) Uint64WithOverflow() (uint64, bool)
  requires z != nil
  ensures  !result1 ==> result0 == uval(z) && 0 <= result0 && result0 <= 18446744073709551615

assume func int256.Zero() *int256.Int
  ensures result != nil && ival(result) == 0

assume func int256.NewInt(x int64) *int256.Int
  ensures result != nil && ival(result) == x

assume func int256.MustFromDecimal(s string) *int256.Int
  ensures result != nil
  ensures s == "170141183460469231731687303715884105727" ==> ival(result) == 170141183460469231731687303715884105727

assume func int256.FromUint256(u *uint256.Uint) *int256.Int
  requires u != nil
  ensures  result != nil && ival(result) == uval(u)

assume pure func (z *int256.Int) IsNeg() bool
  requires z != nil
  ensures  result == (ival(z) < 0)

assume func (z *int256.Int) Abs() *uint256.Uint
  requires z != nil
  ensures  result != nil && uval(result) >= 0
  ensures  ival(z) >= 0 ==> uval(result) == ival(z)
  ensures  ival(z) < 0 ==> uval(result) == -ival(z)

assume func (z *int256.Int) MulOverflow(x *int256.Int, y *int256.Int) (*int256.Int, bool)
  requires z != nil && x != nil && y != nil
  ensures  result0 != nil
  ensures  !result1 ==> ival(result0) == ival(x) * ival(y)

assume func (z *int256.Int) Div(x *int256.Int, y *int256.Int) *int256.Int
  requires z != nil && x != nil && y != nil
  ensures  result != nil && ival(y) != 0
  ensures  !(ival(x) == -57896044618658097711785492504343953926634992332820282019728792003956564819968 && ival(y) == -1) ==> ival(result) == ival(x) / ival(y)

assume pure func (z *int256.Int) IsInt64() bool
  requires z != nil
  ensures  result == (-9223372036854775808 <= ival(z) && ival(z) <= 9223372036854775807)

assume func (z *int256.Int) Int64() int64
  requires z != nil && -9223372036854775808 <= ival(z) && ival(z) <= 9223372036854775807
  ensures  result == ival(z)

assume pure func (z *int256.Int) Gt(x *int256.Int) bool
  requires z != nil && x != nil
  ensures  result == (ival(z) > ival(x))

assume pure func (z *int256.Int) Lt(x *int256.Int) bool
  requires z != nil && x != nil
  ensures  result == (ival(z) < ival(x))

assume pure func (z *int256.Int) ToString() string
  requires z != nil
  ensures  len(result) >= 0

assume func (z *int256.Int) Neg(x *int256.Int) *int256.Int
  requires z != nil && x != nil
  ensures  result != nil
  ensures  ival(x) > -57896044618658097711785492504343953926634992332820282019728792003956564819968 ==> ival(result) == -ival(x)
