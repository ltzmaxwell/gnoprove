package demo

var s []int

// @ ensures len(s) == 1 && cap(s) >= 1 && s[0] == 1
func Swap() int {
	s = []int{1}
	return 0
}

// @ ensures result == 1
func W(cb func(a []int, z int)) int {
	s = []int{5}
	cb(s, Swap())
	return s[0]
}
