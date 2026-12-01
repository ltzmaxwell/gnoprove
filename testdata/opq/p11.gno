package p11

type T struct{ X int }

var g = &T{}

func alias() *T { return g }

func bad() {
	defer func() { recover() }()
	p := alias()
	p.X = 7
}

// @ requires acc(g.X)
// @ ensures  acc(g.X) && res0 == 0
func Good() int { g.X = 0; bad(); return g.X }
