package loopcond

// R93: a named result literally called `result` is a fresh local in Viper
// (result_g). Viper's `result` keyword is legal only in a postcondition, so a
// loop invariant must name the local.
// @ ensures result >= 0
func accumulate(n int) (result int) {
	result = 0
	// @ invariant 0 <= result && result <= n
	for i := 0; i < n; i++ {
		result = result + i
	}
	return result
}

// R94: len of a local slice is its Ref-backed header (xs.slice_len); |xs| is
// a Seq operation and xs is a Ref. This pins the length access in the loop
// condition and in the invariant.
func lengthOfLocal(n int) (total int) {
	xs := make([]int, n)
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + xs[i]
	}
	return total
}

// R94: a comma-ok map index leaves the local slice's type to go/types; len
// must still read the Ref header in the invariant, not a Seq operation.
func sliceFromMap(m map[string][]int) (total int) {
	xs, ok := m["k"]
	_ = ok
	// @ invariant 0 <= i && i <= len(xs)
	for i := 0; i < len(xs); i++ {
		total = total + xs[i]
	}
	return total
}
