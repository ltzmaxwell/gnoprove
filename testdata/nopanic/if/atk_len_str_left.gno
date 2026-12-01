package main

// At len(s) == 1 the sum wraps negative on the VM: C holds and F panics.
// @ nopanic if len(s) + 9223372036854775807 < 0
func F(s string) int {
	if len(s) == 1 {
		panic("one")
	}
	return 0
}
