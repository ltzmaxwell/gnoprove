package overflow

import (
	"math"
	"math/overflow"
	"testing"
)

// Pairs on both sides of each bound: the flag must say exactly when it panics.
var edges = [][2]int64{
	{0, 0}, {1, 2}, {-1, -1}, {math.MaxInt64, 0}, {math.MinInt64, 0},
	{math.MaxInt64, 1}, {math.MaxInt64 - 1, 1}, {math.MinInt64, -1}, {math.MinInt64 + 1, -1},
	{math.MaxInt64, math.MaxInt64}, {math.MinInt64, math.MinInt64}, {0, math.MinInt64},
	{-1, math.MinInt64}, {math.MinInt64, 1}, {-2, math.MaxInt64}, {-1, math.MaxInt64},
	{math.MaxInt64, -1}, {math.MaxInt64, math.MinInt64}, {math.MinInt64, math.MaxInt64},
}

func panics(f func()) (p bool) {
	defer func() {
		if recover() != nil {
			p = true
		}
	}()
	f()
	return
}

// TestFlagsHoldOnTheMachine restates the nopanic flags of overflow.spec: the
// call panics exactly when C is false.
func TestFlagsHoldOnTheMachine(t *testing.T) {
	for _, p := range edges {
		a, b := p[0], p[1]
		// assume func overflow.Add64p(a int64, b int64) int64
		//   nopanic if (b <= 0 || a <= 9223372036854775807 - b) && (b >= 0 || a >= -9223372036854775808 - b)
		if panics(func() { overflow.Add64p(a, b) }) == ((b <= 0 || a <= 9223372036854775807-b) && (b >= 0 || a >= -9223372036854775808-b)) {
			t.Errorf("Add64p(%d, %d): flag and VM disagree", a, b)
		}
		// assume func overflow.Sub64p(a int64, b int64) int64
		//   nopanic if (b >= 0 || a <= 9223372036854775807 + b) && (b <= 0 || a >= -9223372036854775808 + b)
		if panics(func() { overflow.Sub64p(a, b) }) == ((b >= 0 || a <= 9223372036854775807+b) && (b <= 0 || a >= -9223372036854775808+b)) {
			t.Errorf("Sub64p(%d, %d): flag and VM disagree", a, b)
		}
	}
}
