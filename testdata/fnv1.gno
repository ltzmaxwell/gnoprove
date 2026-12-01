package demo

// @ ensures result == 0
func run(cb func(rs []map[string]int)) (res int) {
	rs := []map[string]int{{"k": 0}}
	p := rs[0]
	cb(rs)
	return p["k"]
}
