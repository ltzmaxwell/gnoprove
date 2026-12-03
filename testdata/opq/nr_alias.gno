package nr_alias

var G = []int{7}

// @ ensures res0 == 1
func F(cb func(ps []*[]int)) int {
	s := []int{1}
	ps := []*[]int{&s}
	cb(ps)
	t := *ps[0]
	return t[0]
}
