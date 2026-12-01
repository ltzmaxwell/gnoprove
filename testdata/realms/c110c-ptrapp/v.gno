// PKGPATH: gno.land/r/gnoprove/realms/c110cptrapp

package c110cptrapp

import "gno.land/p/nt/grc721/royalty/v0"

type R = royalty.RoyaltyInfo


type box struct{ S []*R }
var g = &box{}

var own = &royalty.RoyaltyInfo{Bps: 1}

func get(c bool) *royalty.RoyaltyInfo {
	if c {
		return g.S[0]
	}
	return own
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.S = append(g.S, p)
}

func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}

