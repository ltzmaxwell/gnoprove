// PKGPATH: gno.land/r/gnoprove/realms/chalgetrun/runfv
package runfv

import (
	v "gno.land/r/gnoprove/realms/chalgetv"
	ann "gno.land/r/gnoprove/realms/chalgetann"
	fv "gno.land/r/gnoprove/realms/chalgetfv"
)

// chal-getter, chal-getter_ann and chal-getter_fv: the VM runs every write.
func main(cur realm) {
	v.ViaGetter(cross(cur))
	v.ViaHelper(cross(cur))
	v.InLoop(cross(cur))
	ann.ViaGetter(cross(cur))
	ann.ViaHelper(cross(cur))
	fv.ViaFuncValue(cross(cur))
	fv.ViaMethodValue(cross(cur))
	println("owned writes ran")
}

// Output:
// owned writes ran
