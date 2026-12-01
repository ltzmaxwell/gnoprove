// PKGPATH: gno.land/r/gnoprove/realms/chal110brun/runarr
package runarr

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/c110barrval"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// c110b-arrval: get's inferred owned(result) misses g.A[0], an array value field.
func main(cur realm) {
	v.Put(cross(cur), box)
	v.Write(cross(cur))
	println("write ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Bps
