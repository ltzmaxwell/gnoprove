// PKGPATH: gno.land/r/gnoprove/realms/chalowna

// A embeds V's type in its own struct and hands V a pointer into it.
package chalowna

import v "gno.land/r/gnoprove/realms/chalownv"

type AS struct {
	T v.T
}

var as AS

func Run(cur realm) {
	v.Set(cross(cur), &as.T)
}
