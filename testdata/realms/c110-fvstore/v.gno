// PKGPATH: gno.land/r/gnoprove/realms/c110fvstore

// store is run only through a function value: its parameter gets no flow.
package c110fvstore

import "gno.land/p/nt/grc721/royalty/v0"

var g = &royalty.RoyaltyInfo{Bps: 1}

func store(p *royalty.RoyaltyInfo) {
	g = p
}

func get() *royalty.RoyaltyInfo {
	return g
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	f := store
	f(p)
}

func Write(cur realm) {
	b := get()
	b.Bps = 2
}
