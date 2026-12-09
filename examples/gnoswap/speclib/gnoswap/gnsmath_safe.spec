// Machine-verified contracts from gno.land/p/gnoswap/gnsmath/v1/safe_math.gno
// (proved via examples/gnoswap/p_gnsmath_safe_math.spec.gno under -check-overflow).

assume func gnsmath.SafeAddInt64(a int64, b int64) int64
  ensures result == a + b
  ensures -9223372036854775808 <= a + b && a + b <= 9223372036854775807

assume func gnsmath.SafeSubInt64(a int64, b int64) int64
  ensures result == a - b
  ensures -9223372036854775808 <= a - b && a - b <= 9223372036854775807
