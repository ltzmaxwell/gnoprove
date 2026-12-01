package norm1

// @ ensures res0 == 1
func G() int {
	s := []int{1, 2, 3}
	n := 0
	// @ invariant acc(s) && n == i_range && i_range <= 1 && (i_range == 1 ==> len(s) == 0) && (i_range == 0 ==> len(s) == 3)
	for range s {
		s = []int{}
		n++
	}
	return n
}
