package wsid

type T struct{ X, Y int }

// @ ensures result == 5
func F() (r int) {
	t := T{1, 2}
	p := &t.X
	defer func() { r = *p }()
	defer func() { t = T{5, 6} }()
	return 0
}
