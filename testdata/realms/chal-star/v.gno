// PKGPATH: gno.land/r/gnoprove/realms/chalpokev

// Missing write check: `*p = v` writes every field of *p, but only p.F = v is
// checked. A caller's own box makes PokeStar panic on the VM
// (oracle/chal/run1/z_star_filetest.gno); PokeField, the same write by field,
// is refused here and panics there (z_field_filetest.gno).
package chalpokev

import "gno.land/p/nt/grc721/royalty/v0"

// @ ensures p.Bps == 9
func PokeStar(cur realm, p *royalty.RoyaltyInfo) {
	*p = royalty.RoyaltyInfo{Bps: 9}
}

// @ ensures p.Bps == 9
func PokeField(cur realm, p *royalty.RoyaltyInfo) {
	p.Bps = 9
}
