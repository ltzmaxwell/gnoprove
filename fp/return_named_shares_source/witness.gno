package rns

type T struct{ X int }

var g = T{1}

// The VM's named result is the struct returned, not a copy of it.
// @ ensures g.X == old(g.X) && result.X == 9
func Edit() (r T) {
	defer func() { r.X = 9 }()
	return g
}
