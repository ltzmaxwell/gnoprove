package name_cell

// The cell of a is a_c; a program local of that spelling must not be it.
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
