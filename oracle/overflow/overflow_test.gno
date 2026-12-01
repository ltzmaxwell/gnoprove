package overflow

import (
	"math"
	"math/overflow"
	"testing"
)

// Operand pairs whose sum and difference both fit in an int64.
var pairs = [][2]int64{
	{0, 0}, {1, 2}, {-5, 3}, {7, -9}, {-1, -1},
	{math.MaxInt64, 0}, {math.MinInt64, 0}, {math.MaxInt64 - 1, -1},
	{math.MinInt64 + 1, 1}, {math.MaxInt64 / 2, math.MaxInt64 / 2},
	{math.MinInt64 / 2, math.MinInt64 / 2 + 1}, {-1, math.MaxInt64},
}

// TestClausesHoldOnTheMachine restates `speclib/std/overflow.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, p := range pairs {
		a, b := p[0], p[1]
		// The pairs do not overflow, so the VM's + and - are exact here;
		// the range clause holds of any int64, which is the point of it.
		// assume func overflow.Add64p(a int64, b int64) int64
		//   ensures result == a + b
		//   ensures -9223372036854775808 <= result && result <= 9223372036854775807
		if r := overflow.Add64p(a, b); r != a+b || !(math.MinInt64 <= r && r <= math.MaxInt64) {
			t.Errorf("Add64p(%d, %d) = %d", a, b, r)
		}
		// assume func overflow.Sub64p(a int64, b int64) int64
		//   ensures result == a - b
		//   ensures -9223372036854775808 <= result && result <= 9223372036854775807
		if r := overflow.Sub64p(a, b); r != a-b || !(math.MinInt64 <= r && r <= math.MaxInt64) {
			t.Errorf("Sub64p(%d, %d) = %d", a, b, r)
		}
	}
}
