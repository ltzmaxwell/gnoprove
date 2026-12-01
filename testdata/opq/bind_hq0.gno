package demo

type K struct{ X int }

// @ ensures result == 1
func v2(cb func(s []*K)) int {
	hq0 := []*K{&K{X: 1}}
	cb(hq0)
	return hq0[0].X
}
