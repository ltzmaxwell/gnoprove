// PKGPATH: gno.land/r/gnoprove/realms/c107arefvar_badv
// A pointer to another realm's package variable, written through here: the
// pointer carries the other realm's stamp, so the write check must fail.
package c107arefvar_badv

import o "gno.land/r/gnoprove/realms/c107arefvar_bado"

func Set(cur realm) {
	p := o.Ptr()
	*p = 2
}
