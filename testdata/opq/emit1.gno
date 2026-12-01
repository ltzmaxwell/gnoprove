package emit1

import "chain"

var g int

type S struct{ X int }

// A field written before chain.Emit keeps its value after it.
// @ ensures res0 == 7
func Field() int {
	p := &S{}
	p.X = 7
	chain.Emit("e", "k", "v")
	return p.X
}

// A package variable written before chain.Emit keeps its value after it.
// @ ensures res0 == 7
func Global() int {
	g = 7
	chain.Emit("e", "k", "v")
	return g
}
