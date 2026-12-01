// PKGPATH: gno.land/r/gnoprove/realms/chalgetann

// chal-getter with the permission its writes need written by the author; the
// owned clauses are still inferred, beside the author's.
package chalgetann

import "gno.land/p/nt/grc721/royalty/v0"

var box = &royalty.RoyaltyInfo{Bps: 1}

// @ ensures result == box
func get() *royalty.RoyaltyInfo {
	return box
}

// @ requires owns(box.Bps) // assumed at entry: the realm's own box, held between transactions
// @ ensures owns(box.Bps)
func ViaGetter(cur realm) {
	b := get()
	b.Bps = 2
}

// @ requires owns(p.Bps)
// @ ensures owns(p.Bps)
func helper(p *royalty.RoyaltyInfo) {
	p.Bps = 3
}

func ViaHelper(cur realm) {
	r := &royalty.RoyaltyInfo{}
	helper(r)
}
