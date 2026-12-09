// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/safe_math.gno
// (unmodified mainnet GnoSwap, verified under -check-overflow).
//
// Proves exact arithmetic & overflow-freedom for GnoSwap's safe math primitives:
//   - SafeAddInt64 / SafeSubInt64 / SafeMulInt64 / SafeAbsInt64:
//     exact mathematical result with zero signed int64 overflow/underflow
//   - SafeAddUint64 / SafeSubUint64:
//     exact mathematical result with zero unsigned uint64 overflow/underflow
//   - SafeUint64ToInt64 / SafeConvertToInt64 / SafeConvertToInt128:
//     value-preserving range-checked conversions (nil/out-of-range always panic)
//   - SafeMulDivInt64:
//     exact (a * b) / c when a != 0 && b != 0 (and returns 0 when a == 0 || b == 0)
package gnsmath

// @ use "gnoswap/u256_math"

// @ ensures result != nil && ival(result) == 170141183460469231731687303715884105727
func MaxInt128() *i256.Int

// @ ensures result == a + b
// @ ensures -9223372036854775808 <= a + b && a + b <= 9223372036854775807
func SafeAddInt64(a, b int64) int64

// @ ensures result == a - b
// @ ensures -9223372036854775808 <= a - b && a - b <= 9223372036854775807
func SafeSubInt64(a, b int64) int64

// @ ensures result == a * b
// @ ensures -9223372036854775808 <= a * b && a * b <= 9223372036854775807
func SafeMulInt64(a, b int64) int64

// @ ensures (a == 0 || b == 0) ==> result == 0
// @ ensures (a != 0 && b != 0) ==> c != 0 && result == (a * b) / c
// @ ensures (a != 0 && b != 0) ==> -9223372036854775808 <= result && result <= 9223372036854775807
func SafeMulDivInt64(a, b, c int64) int64

// @ ensures a != -9223372036854775808
// @ ensures result >= 0
// @ ensures a >= 0 ==> result == a
// @ ensures a < 0 ==> result == -a
func SafeAbsInt64(a int64) int64

// @ ensures result == a + b
// @ ensures a + b <= 18446744073709551615
func SafeAddUint64(a, b uint64) uint64

// @ ensures a >= b && result == a - b
func SafeSubUint64(a, b uint64) uint64

// @ ensures value <= 9223372036854775807
// @ ensures 0 <= result && result == value
func SafeUint64ToInt64(value uint64) int64

// @ ensures value != nil
// @ ensures 0 <= result && result <= 9223372036854775807 && result == uval(value)
func SafeConvertToInt64(value *u256.Uint) int64

// @ ensures value != nil && result != nil
// @ ensures ival(result) == uval(value) && ival(result) <= 170141183460469231731687303715884105727
func SafeConvertToInt128(value *u256.Uint) *i256.Int
