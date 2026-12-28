package rsd

type T struct{ X int }

var g = T{1}

// The VM copies the returned struct only when the caller stores it, after the defers.
// @ ensures g.X == 0 && result.X == old(g.X)
func Take() T {
	defer func() { g.X = 0 }()
	return g
}
