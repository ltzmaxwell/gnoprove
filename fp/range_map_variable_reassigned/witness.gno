package wit

// @ ensures result <= 2
func F() int {
	m := map[int]int{0: 1, 1: 2}
	r := 0
	// @ invariant owns(m) && owned(m) && r <= 2
	// @ invariant forall k int :: {has(m, k)} has(m, k) ==> m[k] <= 2
	for _, v := range m {
		r = v
		w := m
		w[0] = 9
		w[1] = 9
		m = map[int]int{0: 1, 1: 2}
	}
	return r
}
