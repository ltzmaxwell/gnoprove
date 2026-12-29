package srab147

type T struct{ X int }

// @ invariant t.X >= 0
var t = Mk(3)

// @ ensures result.X == 4
func Mk(n int) T {
	return T{X: n + 1}
}
