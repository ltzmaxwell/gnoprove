package mapwalkedtwicebyoneloop

// @ ensures result == result2
func F() (int, int) {
	o := map[int]int{1: 1, 2: 1}
	m := map[int]int{1: 1, 2: 1}
	a, b := 0, 0
	_ = len(o)
	// @ invariant owns(m) && owns(o) && 0 <= i && i <= 2 && len(o) == 2 && has(o, 1) && o[1] == 1
	// @raw invariant m.map_Int_Int == o.map_Int_Int
	// @raw invariant i >= 1 ==> a == enum(o.map_Int_Int, tmp4_walk)[0]
	// @raw invariant i >= 2 ==> b == a
	for i := 0; i < 2; i++ {
		// @ invariant owns(m) && owns(o) && 0 <= i && i <= 1 && len(o) == 2 && has(o, 1) && o[1] == 1
		// @raw invariant m.map_Int_Int == o.map_Int_Int
		// @raw invariant tmp5 == 0
		// @raw invariant i >= 1 ==> a == enum(o.map_Int_Int, tmp4_walk)[0]
		for k := range m {
			if i == 0 {
				a = k
			} else {
				b = k
			}
			break
		}
		delete(m, 1)
		m[1] = 1
	}
	return a, b
}
