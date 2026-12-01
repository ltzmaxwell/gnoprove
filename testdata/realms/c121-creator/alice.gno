// PKGPATH: gno.land/r/demo/alice

package alice

type Obj struct {
	N int
}

// obj is alice's own struct object; &obj is the captured pointer below.
var obj = Obj{N: 1}

var Closure func()

// Run is the legitimate pattern: alice itself creates the closure in a
// crossing function it declares and runs it, so the closure writes alice's
// own object under alice's authority. Its frame already owns obj.N: an
// authored owns(obj.N) beside it would grant the field twice (T301).
func Run(cur realm) {
	o := &obj
	Closure = func() {
		o.N = 5
	}
	Closure()
}
