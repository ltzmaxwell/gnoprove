package main

// At a == MaxInt64, a + 1 wraps negative on the VM: C holds and F panics.
// @ nopanic if a + 1 < 0
func F(a int) int {
	if a == 9223372036854775807 {
		panic("max")
	}
	return 0
}
