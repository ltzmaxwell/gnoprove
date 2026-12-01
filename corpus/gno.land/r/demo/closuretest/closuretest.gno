// Verbatim from gno.land/r/demo/closuretest but for `// @` lines. The two
// closures are installed by init, a premise; the specs claim what each
// exported call leaves, not what the closures do inside.
package closuretest

// @ use "std/strconv"
import "strconv"

// The stepper only ever adds, so the count never drops below zero.
// @ invariant count >= 0
var (
	count   int
	stepper func() int
)

// init caps the history at ten; the accumulator appends nothing past it.
// @ invariant len(history) <= 10
var (
	accumulator func(int)
	history     []int
)

func init() {
	step := 3
	stepper = func() int {
		count += step
		return count
	}

	maxLen := 10
	history = make([]int, 0, maxLen)
	accumulator = func(val int) {
		if len(history) < maxLen {
			history = append(history, val)
		}
	}
}

// Step advances the stepper one step and returns the new count in decimal.
// That the stepper returns the count it just made is a premise (init).
// @ ensures result == "count=" + strconv.Itoa(count)
func Step() string {
	result := stepper()
	return "count=" + strconv.Itoa(result)
}

// Accumulate appends val while the history has room, then reports its length.
// @ ensures result == "history length=" + strconv.Itoa(len(history))
func Accumulate(val int) string {
	accumulator(val)
	return "history length=" + strconv.Itoa(len(history))
}

// Render reports the count and the history length.
// @ ensures result == "closuretest: count=" + strconv.Itoa(count) + " history=" + strconv.Itoa(len(history))
func Render(_ string) string {
	return "closuretest: count=" + strconv.Itoa(count) + " history=" + strconv.Itoa(len(history))
}
