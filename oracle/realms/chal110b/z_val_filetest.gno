// PKGPATH: gno.land/r/gnoprove/realms/chal110brun/runval
package runval

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/c110bvalstruct"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// c110b-valstruct: get's inferred owned(result) misses g.In.P, a value field.
func main(cur realm) {
	v.Put(cross(cur), box)
	v.Write(cross(cur))
	println("write ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Bps
