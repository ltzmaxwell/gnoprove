package name_ok

// K4 with the true result: the cell and the local a_c stay apart.
// @ ensures result == 1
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
