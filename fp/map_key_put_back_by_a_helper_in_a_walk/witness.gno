package mapkeyputbackbyahelperinawalk

// @ requires owns(m) && has(m, 0) && m[0] == 1
// @ ensures owns(m)
// @raw ensures m.map_Int_Int == old(m.map_Int_Int)
func again(m map[int]int) {
	delete(m, 0)
	m[0] = 1
}

// @ ensures result == 2
func F() int {
	m := map[int]int{0: 1, 1: 2}
	n := 0
	// @ invariant owns(m) && len(m) == 2 && has(m, 0) && m[0] == 1
	// @raw invariant n == tmp2 && tmp2 <= 2
	for range m {
		n++
		if n == 1 {
			again(m)
		}
	}
	return n
}
