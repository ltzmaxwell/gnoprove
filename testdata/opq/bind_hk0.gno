package demo

type K struct{ X int }

// @ ensures result == 1
func e1(cb func(m map[*K]*K)) int {
	p := &K{X: 1}
	hk0 := map[*K]*K{}
	hk0[p] = p
	cb(hk0)
	return p.X
}
