// PKGPATH: gno.land/r/gnoprove/realms/chalrun1/runstar
package runstar

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/chalpokev"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

func main(cur realm) {
	v.PokeStar(cross(cur), box)
	println("star write ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): *(p<VPBlock(1,1)>)
