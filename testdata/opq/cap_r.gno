package demo

// @ ensures result == 0
func run(cb func(r [][]int)) (res int) {
	r := [][]int{{0}}
	p := r[0]
	cb(r)
	return p[0]
}
