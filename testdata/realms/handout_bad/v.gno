// PKGPATH: gno.land/r/gnoprove/realms/boxv

// The victim hands out a /p/ struct it allocated, so the box is V-stamped.
package boxv

import "gno.land/p/nt/grc721/royalty/v0"

var box = &royalty.RoyaltyInfo{Bps: 1}

func Box() *royalty.RoyaltyInfo {
	return box
}
