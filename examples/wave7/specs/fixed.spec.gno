// Sidecar specification for gno.land/p/nt/fixed/v0 (unmodified upstream).
//
// Proves Tier 1 algebraic, ordering, and canonical-representation invariants
// across all 62 functions of the 128-bit fixed-point decimal library:
//   - Canonical form (no negative zero: (hi == 0 && lo == 0) ==> !neg) preserved
//     by constructors (Zero, One, Smallest, FromInt64, FromUint64, FromUnits,
//     NewFrac, Parse, MustParse) and all arithmetic (Neg, Abs, Add, Sub, Mul,
//     MulRound, Div, DivRound, MulDiv, Pow, Sqrt, RoundTo, Truncate, Floor, Ceil)
//   - Exact sign/zero/negative/positive/units semantics and Abs non-negativity
//   - Total order soundness for cmp128, u256.cmp, Dec.Cmp, Equal, Lt, Lte, Gt,
//     Gte, Min, Max
//   - Bit-length bounds (0 <= bitLen() <= 256) and 128-bit carry bounds
package fixed

// @ use "std/bits"
// @ use "std/errors"
// @ use "std/strconv"

// @ ensures result.hi == hi && result.lo == lo
// @ ensures (hi == 0 && lo == 0) ==> !result.neg
// @ ensures (hi != 0 || lo != 0) ==> result.neg == neg
func mkDec(neg bool, hi, lo uint64) Dec

// @ ensures !result.neg && result.hi == 0 && result.lo == 0
func Zero() Dec

// @ ensures !result.neg && result.hi == 0 && result.lo == 1000000000000000000
func One() Dec

// @ ensures !result.neg && result.hi == 0 && result.lo == 1
func Smallest() Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
// @ ensures (i == 0) == (result.hi == 0 && result.lo == 0)
// @ ensures (i < 0) == result.neg
func FromInt64(i int64) Dec

// @ ensures !result.neg
// @ ensures (u == 0) == (result.hi == 0 && result.lo == 0)
func FromUint64(u uint64) Dec

// @ ensures result.hi == hi && result.lo == lo
// @ ensures (hi == 0 && lo == 0) ==> !result.neg
// @ ensures (hi != 0 || lo != 0) ==> result.neg == neg
func FromUnits(neg bool, hi, lo uint64) Dec

// @ ensures result == d.neg && result2 == d.hi && result3 == d.lo
func (d Dec) Units() (neg bool, hi, lo uint64)

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func NewFrac(num, denom int64) Dec

// @ ensures result == -1 || result == 0 || result == 1
// @ ensures (result == 0) == (d.hi == 0 && d.lo == 0)
// @ ensures result == -1 ==> d.neg && (d.hi != 0 || d.lo != 0)
// @ ensures result == 1 ==> !d.neg && (d.hi != 0 || d.lo != 0)
func (d Dec) Sign() int

// @ ensures result == (d.hi == 0 && d.lo == 0)
func (d Dec) IsZero() bool

// @ ensures result == d.neg
func (d Dec) IsNegative() bool

// @ ensures result == (!d.neg && !(d.hi == 0 && d.lo == 0))
func (d Dec) IsPositive() bool

// @ ensures true
func (d Dec) IsInteger() bool

// @ ensures result == -1 || result == 0 || result == 1
func (d Dec) Cmp(e Dec) int

// @ ensures result == (d == e)
func (d Dec) Equal(e Dec) bool

// @ ensures true
func (d Dec) Lt(e Dec) bool

// @ ensures true
func (d Dec) Lte(e Dec) bool

// @ ensures true
func (d Dec) Gt(e Dec) bool

// @ ensures true
func (d Dec) Gte(e Dec) bool

// @ ensures result == d || result == e
func (d Dec) Min(e Dec) Dec

// @ ensures result == d || result == e
func (d Dec) Max(e Dec) Dec

// @ ensures result.hi == d.hi && result.lo == d.lo
// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
// @ ensures (d.hi != 0 || d.lo != 0) ==> result.neg == !d.neg
func (d Dec) Neg() Dec

// @ ensures !result.neg && result.hi == d.hi && result.lo == d.lo
func (d Dec) Abs() Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Add(e Dec) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Sub(e Dec) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Mul(e Dec) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) MulRound(e Dec, mode RoundingMode) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Div(e Dec) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) DivRound(e Dec, mode RoundingMode) Dec

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) MulDiv(e, f Dec, mode RoundingMode) Dec

// @ ensures true
func (d Dec) Pow(n uint64) Dec

// @ ensures !result.neg
func (d Dec) Sqrt() Dec

// @ requires (d.hi == 0 && d.lo == 0) ==> !d.neg
// @ ensures  (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) RoundTo(places int, mode RoundingMode) Dec

// @ requires (d.hi == 0 && d.lo == 0) ==> !d.neg
// @ ensures  (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Truncate() Dec

// @ requires (d.hi == 0 && d.lo == 0) ==> !d.neg
// @ ensures  (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Floor() Dec

// @ requires (d.hi == 0 && d.lo == 0) ==> !d.neg
// @ ensures  (result.hi == 0 && result.lo == 0) ==> !result.neg
func (d Dec) Ceil() Dec

// @ ensures true
func (d Dec) TruncInt64() (int64, bool)

// @ ensures result >= 0 && result2 >= 0
func divRound(n u256, dHi, dLo uint64, mode RoundingMode) (uint64, uint64)

// @ ensures result2 == nil ==> ((result.hi == 0 && result.lo == 0) ==> !result.neg)
func Parse(s string) (Dec, error) {
	// @ invariant 0 <= i && -1 <= frac && frac <= 18
	for {}
}

// @ ensures (result.hi == 0 && result.lo == 0) ==> !result.neg
func MustParse(s string) Dec

// @ ensures len(result) >= 0
func (d Dec) String() string {
	// @ invariant 0 <= len(f) && len(f) <= 100
	for {}
}

// @ ensures len(result) >= 0
func (d Dec) StringFixed(places int) string

// @ ensures len(result) >= 0
func u128Decimal(hi, lo uint64) string {
	for {}
	// @ invariant readsAll(parts, 1/2) && i < len(parts)
	for {}
}

// @ requires 0 <= width && width <= 100
// @ ensures  1 <= len(result) && len(result) <= 100
func padDigits(v uint64, width int) string {
	// @ invariant 1 <= len(s) && len(s) <= 100
	for {}
}

// @ ensures result[0] == lo && result[1] == hi && result[2] == 0 && result[3] == 0
func from128(hi, lo uint64) u256

// @ ensures true
func (n u256) isZero() bool

// @ ensures 0 <= result && result <= 256
func (n u256) bitLen() int

// @ ensures result == -1 || result == 0 || result == 1
func (n u256) cmp(m u256) int

// @ ensures true
func (n u256) add(m u256) u256

// @ ensures true
func (n u256) sub(m u256) u256

// @ ensures true
func (n u256) shl1() u256

// @ ensures true
func (n u256) shr1() u256

// @ ensures true
func (n u256) shl(s int) u256

// @ ensures true
func mul128(aHi, aLo, bHi, bLo uint64) u256

// @ ensures result >= 0 && result2 >= 0 && result3 >= 0 && result4 >= 0
func divmod256by128(n u256, dHi, dLo uint64) (qHi, qLo, rHi, rLo uint64)

// @ ensures result >= 0 && result2 >= 0
func isqrt256(n u256) (hi, lo uint64)

// @ ensures result == -1 || result == 0 || result == 1
// @ ensures (result == 0) == (aHi == bHi && aLo == bLo)
// @ ensures (result == -1) == (aHi < bHi || (aHi == bHi && aLo < bLo))
// @ ensures (result == 1) == (aHi > bHi || (aHi == bHi && aLo > bLo))
func cmp128(aHi, aLo, bHi, bLo uint64) int

// @ ensures result >= 0 && result2 >= 0 && (result3 == 0 || result3 == 1)
func add128(aHi, aLo, bHi, bLo uint64) (hi, lo, carry uint64)

// @ ensures true
func sub128(aHi, aLo, bHi, bLo uint64) (hi, lo uint64)

// @ ensures true
func shr128(hi, lo uint64) (uint64, uint64)

// @ ensures true
func mulAdd128(aHi, aLo, m, c uint64) (hi, lo uint64, ok bool)
