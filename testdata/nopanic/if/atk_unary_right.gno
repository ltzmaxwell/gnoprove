package main

// VM: at n == -1, -n = 1 and MaxInt64 + 1 wraps, so C holds.
// @ nopanic if 9223372036854775807 + -n < 0
func F(n int) int {
	if n == -1 {
		panic("C holds here on the VM")
	}
	return 0
}
