// PKGPATH: gno.land/r/gnoprove/realms/c110pkglit

// a closure held in a package variable stores its parameter into g.
package c110pkglit

import "gno.land/p/nt/grc721/royalty/v0"

var g = &royalty.RoyaltyInfo{Bps: 1}

var keep = func(q *royalty.RoyaltyInfo) {
	g = q
}

func get() *royalty.RoyaltyInfo {
	return g
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	keep(p)
}

func Write(cur realm) {
	b := get()
	b.Bps = 2
}
