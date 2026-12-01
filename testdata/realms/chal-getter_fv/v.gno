// PKGPATH: gno.land/r/gnoprove/realms/chalgetfv

// helper and (*holder).set are reached through a function value and a method
// value: each call asserts their inferred owned(p), and V's own box has it.
package chalgetfv

import "gno.land/p/nt/grc721/royalty/v0"

type holder struct {
	n int
}

func helper(p *royalty.RoyaltyInfo) {
	p.Bps = 3
}

func (h *holder) set(p *royalty.RoyaltyInfo) {
	p.Bps = 4
}

func ViaFuncValue(cur realm) {
	f := helper
	r := &royalty.RoyaltyInfo{}
	f(r)
}

func ViaMethodValue(cur realm) {
	h := &holder{}
	m := h.set
	r := &royalty.RoyaltyInfo{}
	m(r)
}
