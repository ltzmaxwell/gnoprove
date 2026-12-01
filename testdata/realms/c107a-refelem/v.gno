// PKGPATH: gno.land/r/gnoprove/realms/c107arefelemv
// The zrealm16 shape: the pointer to own package var c is stamped where it is
// taken, kept in an element of own package var b, and written through.
package c107arefelemv

var b [1]*int

var c int

// @ ensures c == 2
func SetElem(cur realm) {
	b[0] = &c
	*b[0] = 2
}
