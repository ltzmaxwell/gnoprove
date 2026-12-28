package lwgf

import "gno.land/p/nt/seqid/v0"

// @ invariant g != nil && owns(g.Last) && g.Last == 0

type T struct{ Last seqid.ID }

var g = &T{}

func Get() *T { return g }

// @ ensures result == 0
func Look() int { return int(g.Last) }
