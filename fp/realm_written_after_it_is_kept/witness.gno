// PKGPATH: gno.land/r/realmwrittenafteritiskept
package realmwrittenafteritiskept

type T struct{ Box any }

var saved *T

var n int

// @ ensures n == 5
func F(cur realm) {
	v := &T{}
	saved = v
	v.Box = cur
	n = 5
}
