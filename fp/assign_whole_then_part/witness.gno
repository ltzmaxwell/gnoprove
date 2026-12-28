package wtp

// @ ensures result == 3
func First() int {
	a := [2]int{1, 2}
	a, a[0] = [2]int{8, 9}, 3
	return a[0]
}
