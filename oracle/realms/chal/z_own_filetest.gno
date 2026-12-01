// PKGPATH: gno.land/r/gnoprove/realms/chalrun1/runown
package runown

import a "gno.land/r/gnoprove/realms/chalowna"

func main(cur realm) {
	a.Run(cross(cur))
	println("own-type write ran: X", a.X())
}

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): p<VPBlock(1,1)>.X
