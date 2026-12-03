package e

// @ ensures result == 9
func ArrLoc() (result int) {
	a := [3]int{1, 2, 3}
	// @ invariant len(a) == 3 && i <= 3
	// @raw invariant i >= 1 ==> a[2] == 9
	// @raw invariant i == 3 ==> result_g == 9
	for i, v := range a {
		if i == 0 {
			a[2] = 9
		}
		result = v
	}
	return
}
