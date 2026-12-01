// PKGPATH: gno.land/r/demo/alice

package alice

import "gno.land/p/demo/peter"

// obj is alice's own struct object; Obj hands its address to another realm.
var obj = peter.Obj{N: 1}

func Obj() *peter.Obj {
	return &obj
}

var Closure func()

func SetClosure(cur realm, f func()) {
	Closure = f
}

func ExecuteClosure(cur realm) {
	Closure()
}
