package a

type T struct{ n int }

var g = &T{n: 1}

// @ requires owns(g.n)
func Set() {
	g.n = 5
}

// @ requires owns(g.n)
// @ ensures result == 0
func F(x any) int {
	a := g.n
	println(x)
	return g.n - a
}
