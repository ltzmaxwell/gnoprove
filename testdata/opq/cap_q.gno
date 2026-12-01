package demo

// @ ensures result == 0
func run(cb func(q [][]int)) (res int) {
	q := [][]int{{0}}
	p := q[0]
	cb(q)
	return p[0]
}
