package main

// VM: at n == 0, MaxInt64 + 0 = MaxInt64 and 1 + MaxInt64 wraps, so C holds.
// @ nopanic if 1 + (9223372036854775807 + n) < 0
func F(n int) int {
	if n == 0 {
		panic("C holds here on the VM")
	}
	return 0
}
