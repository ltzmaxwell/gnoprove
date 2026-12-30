package orderoftwoequalmaps

// @ ensures result == result2
func F() (int, int) {
	m := map[int]int{1: 1, 2: 1}
	n := map[int]int{2: 1, 1: 1}
	// @raw assert m.map_Int_Int == n.map_Int_Int
	a, b := 0, 0
	// @ invariant reads(m) && reads(n)
	// @raw invariant tmp5 == 0
	for k := range m {
		a = k
		break
	}
	// @ invariant reads(m) && reads(n)
	// @raw invariant tmp7 == 0
	for k := range n {
		b = k
		break
	}
	return a, b
}
