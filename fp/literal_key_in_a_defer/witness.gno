package lkid

// @ ensures result == 0
func D() (r int) {
	b := true
	if b {
		x := 5
		defer func() { r = map[int]int{x: 9}[5] }()
	}
	if b {
		x := 6
		x++
	}
	return 1
}
