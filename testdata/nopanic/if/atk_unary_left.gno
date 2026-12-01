package main

// VM: at n == -1, -n = 1 and 1 + MaxInt64 wraps, so C holds.
// @ nopanic if -n + 9223372036854775807 < 0
func F(n int) int {
	if n == -1 {
		panic("C holds here on the VM")
	}
	return 0
}
