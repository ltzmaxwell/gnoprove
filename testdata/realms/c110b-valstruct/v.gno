// PKGPATH: gno.land/r/gnoprove/realms/c110bvalstruct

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

func get(c bool) *royalty.RoyaltyInfo {
	if c {
		return g.In.P
	}
	return own
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	g.In.P = p
}

func Write(cur realm) {
	b := get(true)
	b.Bps = 2
}
