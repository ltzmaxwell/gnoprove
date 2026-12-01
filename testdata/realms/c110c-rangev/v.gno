// PKGPATH: gno.land/r/gnoprove/realms/c110crangev

package c110crangev

import "gno.land/p/nt/grc721/royalty/v0"

type R = royalty.RoyaltyInfo

type inner struct{ P *R }
type box struct{ S []inner }
var g = &box{}

var own = &royalty.RoyaltyInfo{Bps: 1}

func get(c bool) *royalty.RoyaltyInfo {
	if c {
		for _, e := range g.S {
			return e.P
		}
	}
	return own
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.S = append(g.S, inner{})
	g.S[0].P = p
}

func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}

