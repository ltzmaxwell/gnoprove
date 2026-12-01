// PKGPATH: gno.land/r/gnoprove/realms/c110twofile

// the writer; the foreign source is in b.gno.
package c110twofile

import "gno.land/p/nt/grc721/royalty/v0"

var g = &royalty.RoyaltyInfo{Bps: 1}

func get() *royalty.RoyaltyInfo {
	return g
}

func Write(cur realm) {
	b := get()
	b.Bps = 2
}
