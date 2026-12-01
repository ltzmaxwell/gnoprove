package demo

// A Go label becomes a Viper one and `goto L` is Viper's own jump. Both
// ends have to sit outside every loop: Viper rejects a jump into one, and
// a jump out of one would leave its invariant unaccounted for. A label
// that fails that test keeps the refusal, and says which end was in a loop.

// The shape p/onbloc/uint256 uses: a switch picks how far to skip ahead
// into a straight-line tail.
// @ ensures n > 192 ==> res0 == 196
// @ ensures n > 64 && n <= 192 ==> res0 == 70
// @ ensures n <= 64 ==> res0 == 7
func skipAhead(n int) int {
	z := 0
	switch {
	case n > 192:
		z = z + 192
		goto sh192
	case n > 64:
		z = z + 64
		goto sh64
	default:
		z = 0
	}
	z = z + 1
sh64:
	z = z + 2
sh192:
	z = z + 4
	return z
}

// A backward jump is a loop Viper cannot see an invariant for, so it is
// refused rather than proved; this one only goes forward.
// @ ensures skip ==> res0 == 2
// @ ensures !skip ==> res0 == 3
func forwardOnly(skip bool) int {
	n := 0
	if skip {
		goto done
	}
	n = n + 1
done:
	n = n + 2
	return n
}
