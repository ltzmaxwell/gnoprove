package rohf

type T struct{ X, Y int }

// @ ensures result.X == 7
func F() (r T) {
	p := &r.X
	defer func() { *p = 7 }()
	return T{5, 6}
}
