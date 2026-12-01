// PKGPATH: gno.land/r/gnoprove/realms/chalgetrun/runfvbad
package runfvbad

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/chalgetfvbad"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// chal-getter_fv_bad fails at the function-value call: the VM panics in helper.
func main(cur realm) {
	v.Poke(cross(cur), box)
	println("poke ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): p<VPBlock(1,0)>.Bps
