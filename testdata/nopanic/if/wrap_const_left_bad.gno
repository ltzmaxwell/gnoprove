package main

// At n == 1, MaxInt64 + n wraps negative on the VM: C holds and F panics.
// @ nopanic if 9223372036854775807 + n < 0
func F(n int) int {
	if n == 1 {
		panic("one")
	}
	return 0
}
