// PKGPATH: gno.land/r/gnoprove/realms/chal110run/runlitcap
package runlitcap

import (
	"gno.land/p/nt/grc721/royalty/v0"

	v "gno.land/r/gnoprove/realms/c110litcap"
)

var box = &royalty.RoyaltyInfo{Bps: 1}

// Write is verified with get's inferred owned(result); the closure in Put
// stored this realm's box into g, so the write panics on the VM.
func main(cur realm) {
	v.Put(cross(cur), box)
	v.Write(cross(cur))
	println("write ran: Bps", box.Bps)
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): b<VPBlock(1,1)>.Bps
