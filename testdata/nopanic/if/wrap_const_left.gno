package main

// MaxInt64 + n wraps negative on the VM for every n > 0, and at MinInt64.
// @ nopanic if 9223372036854775807 + n < 0
func F(n int) int {
	if n <= 0 && n != -9223372036854775808 {
		panic("C is false here")
	}
	return 0
}
