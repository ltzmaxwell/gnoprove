// PKGPATH: gno.land/r/gnoprove/realms/chalinitc1

// C1: holds a closure (as crossrealm's Closure). Not proved.
package chalinitc1

var Closure func()

func SetClosure(f func()) {
	Closure = f
}

func ExecuteClosure() {
	Closure()
}
