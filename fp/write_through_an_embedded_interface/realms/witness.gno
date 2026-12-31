// PKGPATH: gno.land/r/demo/writethroughanembeddedinterface
package writethroughanembeddedinterface

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Set2(oth.Get())
	return 5
}
