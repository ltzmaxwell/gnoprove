package narr6

// @ ensures res0 == 6
func G() int {
	a := [3]int{1, 2, 3}
	n := 0
	// @ invariant len(a) == 3 && i_range <= 3 && (i_range == 0 ==> n == 0) && (i_range == 1 ==> n == 1) && (i_range == 2 ==> n == 3) && (i_range == 3 ==> n == 6) && (i_range >= 1 ==> a[2] == 100)
	for _, v := range a {
		a[2] = 100
		n += v
	}
	return n
}
