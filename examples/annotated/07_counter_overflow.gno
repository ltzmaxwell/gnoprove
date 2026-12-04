// Excerpt from gno.land/r/demo/counter/counter.gno (Increment).
//
// Bug: Increment() performs unchecked `counter++`, which wraps from MaxInt64
// to MinInt64 on overflow.
//
// Run:
//   gnoprove -check-overflow -verify -vacuity examples/annotated/07_counter_overflow.gno
package counter_showcase

const maxInt64 = 9223372036854775807

// IncrementBuggy is the verbatim arithmetic of counter.Increment().
// Under -check-overflow, Silicon flags `counter + 1`.
func IncrementBuggy(counter int) int {
	counter++
	return counter
}

// IncrementFixed guards against signed int64 overflow before incrementing.
func IncrementFixed(counter int) int {
	if counter == maxInt64 {
		panic("counter overflow")
	}
	counter++
	return counter
}
