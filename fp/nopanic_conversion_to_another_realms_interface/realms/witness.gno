// PKGPATH: gno.land/r/demo/nopanicconversiontoanotherrealmsinterface
package nopanicconversiontoanotherrealmsinterface

import "gno.land/r/demo/oth"

type U struct{ n int }

// @ nopanic
func (u *U) M() int { return 1 }

// @ nopanic
// @ ensures result == 1
func F() int {
	u := &U{1}
	i := oth.I(u)
	if i == nil {
		return 0
	}
	return 1
}
