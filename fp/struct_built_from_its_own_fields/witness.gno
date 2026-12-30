package structbuiltfromitsownfields

type T struct{ x, y int }

// @ ensures result == 3
func F() int {
	t := T{5, 6}
	p := &t
	t = T{3, t.x}
	return p.y
}
