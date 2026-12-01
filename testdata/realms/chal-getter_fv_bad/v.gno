// PKGPATH: gno.land/r/gnoprove/realms/chalgetfvbad

// A pointer from outside reaches helper through a function value: the call
// asserts helper's inferred owned(p) and fails, as the write panics on the VM.
package chalgetfvbad

import "gno.land/p/nt/grc721/royalty/v0"

func helper(p *royalty.RoyaltyInfo) {
	p.Bps = 3
}

func Poke(cur realm, p *royalty.RoyaltyInfo) {
	f := helper
	f(p)
}
