package ptc

type P struct{ X, Y int }

// @ ensures result == 1
func Copied() int {
	p := &P{1, 2}
	q := P{0, 0}
	p.X, q = 9, *p
	return q.X
}
