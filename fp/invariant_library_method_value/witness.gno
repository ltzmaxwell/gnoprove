package ilmv

import "gno.land/p/nt/seqid/v0"

type T struct{ c seqid.ID }

// @ invariant g != nil && owns(g.c) && g.c == 0
var g = &T{}
var next = g.c.Next

func Go() { next() }

// @ ensures result == 0
func Look() int { return int(g.c) }
