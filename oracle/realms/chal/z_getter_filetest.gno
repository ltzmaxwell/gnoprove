// PKGPATH: gno.land/r/gnoprove/realms/chalrun1/rungetter
package rungetter

import (
	a "gno.land/r/gnoprove/realms/chalpagera"
	v "gno.land/r/gnoprove/realms/chalgetv"
)

func main(cur realm) {
	v.ViaGetter(cross(cur))
	v.ViaHelper(cross(cur))
	println("getter and helper writes ran")
	a.Touch(cross(cur))
	println("page write ran")
}

// Output:
// getter and helper writes ran

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): page<VPBlock(1,1)>.PageNumber
