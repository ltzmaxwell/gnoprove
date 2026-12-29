// PKGPATH: gno.land/r/demo/rrib182
package rrib182

import "gno.land/p/nt/seqid/v0"

// @ invariant g != nil && (owns(g.Last) && g.Last == 0) && true

type T struct{ Last seqid.ID }

var g = &T{}

func Get() *T { return g }

// @ ensures result == 0
func Look() int { return int(g.Last) }
