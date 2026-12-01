// PKGPATH: gno.land/r/gnoprove/realms/ownedv

// docs/specs.md shape 1: an entry writes through a /p/-typed pointer it
// receives, so it owes owned(p): on the VM a caller's own box would panic.
package ownedv

import "gno.land/p/nt/grc721/royalty/v0"

// @ requires owned(r)
func SetBps(cur realm, r *royalty.RoyaltyInfo, bps int64) {
	r.Bps = bps
}

// Fresh passes its own box: allocated here, so owned.
func Fresh(cur realm) {
	r := &royalty.RoyaltyInfo{}
	SetBps(cur, r, 5)
}
