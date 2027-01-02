// PKGPATH: gno.land/r/realmbyasecondname
package realmbyasecondname

type T struct{ Box any }

var saved T

var n int

// @ ensures n == 5
func F(cur realm) {
	var w T
	p := &w
	p.Box = cur
	saved = w
	n = 5
}
