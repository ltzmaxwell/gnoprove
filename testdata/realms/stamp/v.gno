// PKGPATH: gno.land/r/gnoprove/realms/stampv

// Bump allocates a /p/ struct, hands it to the attacker, then writes it: only
// the post-allocation stamp discharges the write check (-no-stamps fails it).
package stampv

import (
	"gno.land/p/nt/grc721/royalty/v0"

	a "gno.land/r/gnoprove/realms/stampa"
)

var last int64

// @ ensures last == 7
func Bump(cur realm) {
	r := &royalty.RoyaltyInfo{Bps: 1}
	a.Take(cross(cur), r)
	r.Bps = 7
	last = r.Bps
}
