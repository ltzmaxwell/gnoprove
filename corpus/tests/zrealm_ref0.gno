// PKGPATH: gno.land/r/test
package test

// Realm filetest: ref of a concrete type in a realm.
// This works correctly since xv.TV.T matches the static type.

var x int

// @ ensures  x == 1
func init() {
	x = 1
}

// @ requires cur.IsCurrent()
// @ ensures  cur.IsCurrent()
func main(cur realm) {
	p := &x
	*p = 2
	println(x)
}

// Output:
// 2
