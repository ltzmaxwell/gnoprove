// PKGPATH: gno.land/r/gnoprove/realms/c110barrval

package c110barrval

import "gno.land/p/nt/grc721/royalty/v0"

type box struct {
	A [1]*royalty.RoyaltyInfo
}

var g = &box{}

var own = &royalty.RoyaltyInfo{Bps: 1}

func get(c bool) *royalty.RoyaltyInfo {
	if c {
		return g.A[0]
	}
	return own
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.A[0] = p
}

func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}
