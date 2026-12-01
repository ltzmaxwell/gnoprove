// PKGPATH: gno.land/r/gnoprove/realms/chal110crun/runapp
package runapp

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/c110csliceapp"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// c110csliceapp: get's inferred owned(result) misses an append onto a nil slice.
func main(cur realm) {
	v.Put(cross(cur), box)
	v.Write(cross(cur))
	println("write ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Bps
