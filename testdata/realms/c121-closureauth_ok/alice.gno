// PKGPATH: gno.land/r/demo/alice

package alice

var Closure func()

func SetClosure(cur realm, f func()) {
	Closure = f
}

func ExecuteClosure(cur realm) {
	Closure()
}
