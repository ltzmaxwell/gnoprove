// A local whose address is taken, defined by a multi-value := from a call,
// lives in a cell allocated before the call (p/nt/bptree's stack_c).
package multidefine

// @ ensures res0 == 4 && res1 == 3
func two() (int, int) {
	return 4, 3
}

// @ requires acc(*s) && 0 <= v && *s <= 9223372036854775807 - v
// @ ensures  acc(*s) && *s == old(*s) + v
func push(s *int, v int) {
	*s = *s + v
}

// @ ensures res0 == 7
func Count() int {
	s, n := two()
	push(&s, n)
	return s
}
