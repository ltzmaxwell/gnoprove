// PKGPATH: gno.land/r/gnoprove/realms/chalgetbad

// helper owes owned(p), inferred; Leak hands it a pointer from outside, so
// the call fails on that requires: a caller's own box panics there on the VM.
package chalgetbad

import "gno.land/p/nt/grc721/royalty/v0"

func helper(p *royalty.RoyaltyInfo) {
	p.Bps = 3
}

func Leak(cur realm, p *royalty.RoyaltyInfo) {
	helper(p)
}
