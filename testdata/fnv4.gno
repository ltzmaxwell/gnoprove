package demo

type S struct{ xs []int }

// @ ensures result == 0
func run(cb func(rs []*S)) (res int) {
	s := &S{xs: []int{0}}
	rs := []*S{s}
	p := rs[0].xs
	cb(rs)
	return p[0]
}
