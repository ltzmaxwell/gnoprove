package asgptr

type T struct{ X int }

var g = &T{1}

// @ requires owns(g.X)
// @ ensures owns(g.X) && g.X == 5 && result == 7
func renew() int { g = &T{5}; return 7 }

// The VM reads the pointer g before the call, so the store lands in the old T.
// @ ensures result == 7
func Store() int {
	g = &T{1}
	g.X = renew()
	return g.X
}
