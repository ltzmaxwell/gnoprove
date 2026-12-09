// The math/bits 64-bit word operations used by fixed-point and big-integer
// packages. Every clause is restated in oracle/bits and run on the VM.

assume pure func bits.Len64(x uint64) int
  ensures 0 <= result && result <= 64 && (result == 0) == (x == 0)

assume pure func bits.LeadingZeros64(x uint64) int
  ensures 0 <= result && result <= 64 && (result == 64) == (x == 0)

assume func bits.Add64(x uint64, y uint64, carry uint64) (uint64, uint64)
  ensures result0 >= 0 && (result1 == 0 || result1 == 1)
  ensures (carry == 0 || carry == 1) && result1 == 0 ==> result0 == x + y + carry

assume func bits.Sub64(x uint64, y uint64, borrow uint64) (uint64, uint64)
  ensures result0 >= 0 && (result1 == 0 || result1 == 1)
  ensures (borrow == 0 || borrow == 1) ==> (result1 == 0) == (x >= y + borrow)
  ensures (borrow == 0 || borrow == 1) && result1 == 0 ==> result0 == x - y - borrow

assume func bits.Mul64(x uint64, y uint64) (uint64, uint64)
  ensures result0 >= 0 && result1 >= 0
  ensures (x == 0 || y == 0) ==> result0 == 0 && result1 == 0
  ensures result0 == 0 ==> result1 == x * y

assume func bits.Div64(hi uint64, lo uint64, y uint64) (uint64, uint64)
  requires y > 0 && hi < y
  ensures  result0 >= 0 && result1 >= 0 && result1 < y
  ensures  hi == 0 ==> result0 == lo / y && result1 == lo % y
