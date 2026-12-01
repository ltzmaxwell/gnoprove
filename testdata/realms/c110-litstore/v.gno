// PKGPATH: gno.land/r/gnoprove/realms/c110litstore

// a closure run through its value stores its parameter: no flow to g.
package c110litstore

import "gno.land/p/nt/grc721/royalty/v0"

var g = &royalty.RoyaltyInfo{Bps: 1}

func get() *royalty.RoyaltyInfo {
	return g
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	f := func(q *royalty.RoyaltyInfo) {
		g = q
	}
	f(p)
}

func Write(cur realm) {
	b := get()
	b.Bps = 2
}
