package nr_ok

// @ ensures res0 == 5
func F(cb func(ps []*[]int)) int {
	x := 5
	s := []int{1}
	ps := []*[]int{&s}
	cb(ps)
	return x
}
