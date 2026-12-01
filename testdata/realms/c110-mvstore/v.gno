// PKGPATH: gno.land/r/gnoprove/realms/c110mvstore

// a method value stores its argument: no flow to g.
package c110mvstore

import "gno.land/p/nt/grc721/royalty/v0"

type holder struct {
	n int
}

var g = &royalty.RoyaltyInfo{Bps: 1}

func (h *holder) keep(q *royalty.RoyaltyInfo) {
	g = q
}

func get() *royalty.RoyaltyInfo {
	return g
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	h := &holder{}
	m := h.keep
	m(p)
}

func Write(cur realm) {
	b := get()
	b.Bps = 2
}
