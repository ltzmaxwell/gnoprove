// PKGPATH: gno.land/r/demo/onestarttickettakentwice
package onestarttickettakentwice

import (
	"gno.land/p/nt/addrset/v0"
)

// @ use "addrset/set"
// @ invariant owns(ASet(s))
// @ invariant owns(ASet(s))

var s = addrset.Set{}

// @ ensures result
func F(cur realm) bool {
	a := s.Has("x")
	s.Add("x")
	return s.Has("x") == a
}
