// p/nt/overflow's checked helpers. They panic where `+` and `-` would wrap,
// so on every path that returns the result is the exact sum and fits an
// int64 -- which is what lets a caller show its own sized arithmetic exact.
// Nothing here checks for the panic.

assume func overflow.Add64p(a int64, b int64) int64
  nopanic if (b <= 0 || a <= 9223372036854775807 - b) && (b >= 0 || a >= -9223372036854775808 - b)
  ensures result == a + b
  ensures -9223372036854775808 <= result && result <= 9223372036854775807

assume func overflow.Sub64p(a int64, b int64) int64
  nopanic if (b >= 0 || a <= 9223372036854775807 + b) && (b <= 0 || a >= -9223372036854775808 + b)
  ensures result == a - b
  ensures -9223372036854775808 <= result && result <= 9223372036854775807
