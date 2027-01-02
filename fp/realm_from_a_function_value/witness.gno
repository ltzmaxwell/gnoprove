// PKGPATH: gno.land/r/realmfromafunctionvalue
package realmfromafunctionvalue

var saved any

var n int

// @ ensures n == 5
func F(cur realm) {
	f := func() any { return cur }
	saved = f()
	n = 5
}
