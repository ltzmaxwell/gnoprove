package demo

type K struct{ X int }

// @ ensures result == 0
func run(cb func(m map[*K][]int), k int) (res int) {
	kk := &K{}
	m := map[*K][]int{kk: {0}}
	cb(m)
	return 0
}
