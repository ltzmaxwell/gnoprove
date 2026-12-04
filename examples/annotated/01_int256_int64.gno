// Excerpt from gno.land/p/onbloc/int256/v0/conversion.gno (Int.Int64).
//
// Bug: Int64() guards with `BitLen() > 64` instead of `> 63` (for non-negative
// values), so any value in [2^63, 2^64-1] passes the guard and silently wraps
// into a negative int64 (e.g. +MaxUint64 -> -1, MaxInt64+1 -> MinInt64).
//
// Run:
//   gnoprove -verify -vacuity examples/annotated/01_int256_int64.gno
package int256_showcase

// Int64Buggy models the non-negative path of Int.Int64():
//   if z.value.BitLen() > 64 { panic(...) }
//   return int64(z.value.Uint64())
//
// Here bitLen == 64 allows val in [2^63, 2^64-1], which wraps negative.
// @ requires 0 <= val && val <= 18446744073709551615
// @ requires bitLen == 64 ==> val >= 9223372036854775808
// @ requires bitLen <= 63 ==> val <= 9223372036854775807
// @ ensures  result >= 0
func Int64Buggy(val uint64, bitLen int) int64 {
	if bitLen > 64 {
		panic("overflow: int256 does not fit in int64 type")
	}
	return int64(val)
}

// Int64Fixed guards with `bitLen > 63` (equivalently `val > math.MaxInt64`).
// @ requires 0 <= val && val <= 18446744073709551615
// @ requires bitLen == 64 ==> val >= 9223372036854775808
// @ requires bitLen <= 63 ==> val <= 9223372036854775807
// @ ensures  result >= 0
func Int64Fixed(val uint64, bitLen int) int64 {
	if bitLen > 63 {
		panic("overflow: int256 does not fit in int64 type")
	}
	return int64(val)
}
