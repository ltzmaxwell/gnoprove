package demo

// @ ensures result == 0
func run(cb func(rs [][][]int)) (res int) {
	rs := [][][]int{{{0}}}
	p := rs[0][0]
	cb(rs)
	return p[0]
}
