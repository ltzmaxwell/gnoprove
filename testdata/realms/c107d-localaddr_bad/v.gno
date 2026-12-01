// PKGPATH: gno.land/r/gnoprove/realms/c107dlocaladdrbadv
// The pointer stored into the element comes from another realm, so the
// later write through it carries that realm's stamp and its check fails.
package c107dlocaladdrbadv

import o "gno.land/r/gnoprove/realms/c107dlocaladdrbado"

var b [1]*o.B

func Set(cur realm) {
	b[0] = o.Ptr()
	b[0].N = 2
}
