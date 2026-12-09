package bitsoracle

import (
	"math/bits"
	"testing"
)

func TestBitsContracts(t *testing.T) {
	const maxU64 = ^uint64(0)
	samples := []uint64{0, 1, 2, 7, 10, 1 << 32, maxU64 - 1, maxU64}

	for _, x := range samples {
		// assume pure func bits.Len64(x uint64) int
		//   ensures 0 <= result && result <= 64 && (result == 0) == (x == 0)
		if n := bits.Len64(x); !(0 <= n && n <= 64 && (n == 0) == (x == 0)) {
			t.Fatalf("Len64(%d) = %d", x, n)
		}
		// assume pure func bits.LeadingZeros64(x uint64) int
		//   ensures 0 <= result && result <= 64 && (result == 64) == (x == 0)
		if n := bits.LeadingZeros64(x); !(0 <= n && n <= 64 && (n == 64) == (x == 0)) {
			t.Fatalf("LeadingZeros64(%d) = %d", x, n)
		}
	}

	for _, x := range samples {
		for _, y := range samples {
			for _, c := range []uint64{0, 1} {
				// assume func bits.Add64(x uint64, y uint64, carry uint64) (uint64, uint64)
				//   ensures result0 >= 0 && (result1 == 0 || result1 == 1)
				//   ensures (carry == 0 || carry == 1) && result1 == 0 ==> result0 == x + y + carry
				if s, co := bits.Add64(x, y, c); !(co == 0 || co == 1) || (co == 0 && s != x+y+c) {
					t.Fatalf("Add64(%d,%d,%d) = (%d,%d)", x, y, c, s, co)
				}
			}
			for _, b := range []uint64{0, 1} {
				noUnderflow := x >= y && x-y >= b
				// assume func bits.Sub64(x uint64, y uint64, borrow uint64) (uint64, uint64)
				//   ensures result0 >= 0 && (result1 == 0 || result1 == 1)
				//   ensures (borrow == 0 || borrow == 1) ==> (result1 == 0) == (x >= y + borrow)
				//   ensures (borrow == 0 || borrow == 1) && result1 == 0 ==> result0 == x - y - borrow
				if d, bo := bits.Sub64(x, y, b); !(bo == 0 || bo == 1) || (bo == 0) != noUnderflow || (bo == 0 && d != x-y-b) {
					t.Fatalf("Sub64(%d,%d,%d) = (%d,%d)", x, y, b, d, bo)
				}
			}
			// assume func bits.Mul64(x uint64, y uint64) (uint64, uint64)
			//   ensures result0 >= 0 && result1 >= 0
			//   ensures (x == 0 || y == 0) ==> result0 == 0 && result1 == 0
			//   ensures result0 == 0 ==> result1 == x * y
			if hi, lo := bits.Mul64(x, y); ((x == 0 || y == 0) && (hi != 0 || lo != 0)) || (hi == 0 && lo != x*y) {
				t.Fatalf("Mul64(%d,%d) = (%d,%d)", x, y, hi, lo)
			}
		}
	}

	for _, y := range []uint64{1, 2, 7, 10, 10000000000000000000, maxU64} {
		for _, hi := range []uint64{0, 1, y - 1} {
			if hi >= y {
				continue
			}
			for _, lo := range []uint64{0, 1, 42, maxU64} {
				// assume func bits.Div64(hi uint64, lo uint64, y uint64) (uint64, uint64)
				//   requires y > 0 && hi < y
				//   ensures  result0 >= 0 && result1 >= 0 && result1 < y
				//   ensures  hi == 0 ==> result0 == lo / y && result1 == lo % y
				if q, r := bits.Div64(hi, lo, y); r >= y || (hi == 0 && (q != lo/y || r != lo%y)) {
					t.Fatalf("Div64(%d,%d,%d) = (%d,%d)", hi, lo, y, q, r)
				}
			}
		}
	}
}
