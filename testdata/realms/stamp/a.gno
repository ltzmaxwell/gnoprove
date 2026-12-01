// PKGPATH: gno.land/r/gnoprove/realms/stampa

// The attacker keeps the box V handed it. Its write to the box would panic
// on the VM (V stamped it): that write is handout_bad.
package stampa

import "gno.land/p/nt/grc721/royalty/v0"

var held *royalty.RoyaltyInfo

func Take(cur realm, r *royalty.RoyaltyInfo) {
	held = r
}
