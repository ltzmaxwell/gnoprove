// PKGPATH: gno.land/r/gnoprove/realms/thirdr3

// R3: imports V and leaves a crossing closure in C that re-enters V.Reset.
// Not proved; oracle/realms/third runs it.
package thirdr3

import (
	v "gno.land/r/gnoprove/realms/thirdv"
	"gno.land/r/tests/vm/crossrealm"
)

func Arm(cur realm) {
	crossrealm.SetClosure2(cross(cur), func(cur realm) {
		v.Reset(cross(cur))
	})
}
