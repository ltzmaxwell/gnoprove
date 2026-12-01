// PKGPATH: gno.land/r/gnoprove/realms/c110csliceapp

package c110csliceapp

import "gno.land/p/nt/grc721/royalty/v0"

type R = royalty.RoyaltyInfo

type inner struct{ P *R }
type box struct{ S []inner }
var g = &box{}

var own = &royalty.RoyaltyInfo{Bps: 1}

func get(c bool) *royalty.RoyaltyInfo {
	if c {
		return g.S[0].P
	}
	return own
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.S = append(g.S, inner{P: p})
}

func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}

