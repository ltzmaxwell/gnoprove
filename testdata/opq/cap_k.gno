package demo

// @ ensures result == 0
func run(cb func(k map[string][]int)) (res int) {
	k := map[string][]int{"a": {0}}
	p := k["a"]
	cb(k)
	return p[0]
}
