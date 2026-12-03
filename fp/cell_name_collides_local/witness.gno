package demo

// @ ensures result == 2
func K4() int {
	v := 1
	w := 2
	a := &v
	qa := &w
	a_c := &qa
	pp := &a
	_ = pp
	_ = a_c
	return *a
}
