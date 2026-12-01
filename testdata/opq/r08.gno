package r08

type I interface{ M() }
type T struct{ X int }
type W struct{ P *T }

var g = &T{}
var w = &W{P: g}

func Bad() {
	defer func() { recover() }()
	w.P.X = 7
}

// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 0
func good(i I) {
	g.X = 0
	i.M()
}
