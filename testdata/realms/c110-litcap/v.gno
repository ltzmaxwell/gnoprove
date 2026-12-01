// PKGPATH: gno.land/r/gnoprove/realms/c110litcap

// a closure run through its value: its parameter q gets no flow, so the
// captured tmp, and then g, are never seen holding the caller's p.
package c110litcap

import "gno.land/p/nt/grc721/royalty/v0"

var g = &royalty.RoyaltyInfo{Bps: 1}

// @ ensures result == h
func pick(h *royalty.RoyaltyInfo) *royalty.RoyaltyInfo {
	return h
}

func Put(cur realm, p *royalty.RoyaltyInfo) {
	tmp := g
	f := func(q *royalty.RoyaltyInfo) {
		tmp = q
	}
	f(p)
	if tmp != nil {
		g = tmp
	}
}

// @ requires owns(g.Bps)
// @ ensures owns(g.Bps)
func Write(cur realm) {
	b := pick(g)
	b.Bps = 2
}
