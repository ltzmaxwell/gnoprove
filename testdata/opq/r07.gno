package r07

type I interface{ M() }
type T struct{ X int }

var g = &T{}

func alias() *T { return g }

func Bad() {
	defer func() { recover() }()
	p := alias()
	p.X = 7
}

// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 0
func good(i I) {
	g.X = 0
	i.M()
}
