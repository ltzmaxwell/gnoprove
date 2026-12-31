package hiddenloopnametakenbyalocal

func G(k int) bool {
	xs := []int{0, 1}
	k_obj := 9
	p := &k_obj
	*p = 10
	// @ assert for each x in xs: x == k_obj
	return xs[0] == k_obj && xs[1] == k_obj
}
