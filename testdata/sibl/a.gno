package sibl

// @ ensures res0 == 0
func A() int {
	p := new(T)
	B(p)
	return p.X
}
