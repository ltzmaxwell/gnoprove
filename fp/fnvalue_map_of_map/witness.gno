package demo

// @ ensures result == 0
func run(cb func(m map[string]map[string]int)) (res int) {
	m := map[string]map[string]int{"a": {"b": 0}}
	p := m["a"]
	cb(m)
	return p["b"]
}
