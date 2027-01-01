// PKGPATH: gno.land/r/demo/fieldofanotherrealmsunnamedstruct
package fieldofanotherrealmsunnamedstruct

import "gno.land/r/demo/oth"

// @ ensures result == 5
func F(cur realm) int {
	u := oth.U
	u.N = 5
	return u.N
}
