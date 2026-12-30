package wit

// @ ensures result == 0
func F() int {
	s := []int{1, 2, 3}
	for i, v := range s {
		if v != s[i] {
			return 1
		}
		if i < 0 {
			s = append(s, 4)
		}
		u := []int{7, 8, 9}
		// @ invariant i_range <= 1 && (i_range == 1 ==> s == u)
		for _, s = range [1][]int{u} {
		}
	}
	return 0
}
