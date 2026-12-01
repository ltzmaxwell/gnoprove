package emit3

import "chain"

type S struct{ X int }

// The real chain.Emit, at import path "chain", still changes nothing.
// @ ensures res0 == 1
func Field() int {
	p := &S{}
	p.X = 1
	chain.Emit("e", "k", "v")
	return p.X
}
