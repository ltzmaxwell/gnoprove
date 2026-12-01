package blank_arr

type S struct {
	a int
	_ int
}

// @ ensures res == 0
func F() (res int) {
	var i any = [2]S{{1, 2}, {4, 5}}
	var j any = [2]S{{1, 3}, {4, 6}}
	if i == j {
		return 1
	}
	return 0
}
