package norm3b

// @ ensures res0 == 3
func G() int {
	s := []int{1, 2, 3}
	n := 0
	// @ invariant acc(s) && n == i_range && i_range <= 3
	for range s {
		s = []int{}
		n++
	}
	return n
}
