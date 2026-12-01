// PKGPATH: gno.land/r/gnoprove/realms/chalgetrun/runbad
package runbad

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/chalgetbad"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// chal-getter_bad fails on helper's inferred owned(p): the VM panics there.
func main(cur realm) {
	v.Leak(cross(cur), box)
	println("leak ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): p<VPBlock(1,0)>.Bps
