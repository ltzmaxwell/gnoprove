// PKGPATH: gno.land/r/gnoprove/realms/c110litfield

// a closure stores its parameter into a field of an own object; the getter
// returns that field.
package c110litfield

import "gno.land/p/nt/grc721/royalty/v0"

type slot struct {
	r *royalty.RoyaltyInfo
}

var s = &slot{r: &royalty.RoyaltyInfo{Bps: 1}}

func get() *royalty.RoyaltyInfo {
	return s.r
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	set := func(h *slot, q *royalty.RoyaltyInfo) {
		h.r = q
	}
	set(s, p)
}

func Write(cur realm) {
	get().Bps = 2
}
