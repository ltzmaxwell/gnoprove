// PKGPATH: gno.land/r/gnoprove/realms/c110bvalstruct

// c110b-valstruct with the permissions its reads and writes need: get's
// result is inferred owned, but g.In.P (a value field) holds what Put stored.
package c110bvalstruct

import "gno.land/p/nt/grc721/royalty/v0"

type inner struct {
	P *royalty.RoyaltyInfo
}

type box struct {
	In inner
}

var g = &box{}

var own = &royalty.RoyaltyInfo{Bps: 1}

// @ requires owns(g.In)
// @ ensures owns(g.In) && g.In == old(g.In)
// @ ensures c ==> result == g.In.P
func get(c bool) *royalty.RoyaltyInfo {
	if c {
		return g.In.P
	}
	return own
}

// @ requires owns(g.In)
// @ ensures owns(g.In)
func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.In.P = p
}

// @ requires owns(g.In) && owns(g.In.P.Bps)
// @ ensures owns(g.In)
func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}
