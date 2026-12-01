// PKGPATH: gno.land/r/gnoprove/realms/c123litglobal2v
// The realm-to-realm shape: a closure literal here writes a package variable,
// and the realm that receives it calls it back. It verifies (T123).
package c123litglobal2v

var count int

var closure func()

func init() {
	closure = func() {
		count = 5
	}
}

func Run(cur realm) {
	closure()
}
