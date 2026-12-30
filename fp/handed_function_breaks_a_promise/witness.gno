// PKGPATH: gno.land/r/demo/handedfunctionbreaksapromise

// @ invariant g != 4
package handedfunctionbreaksapromise

var g int

func set4() { g = 4 }

func run(f func()) { f() }

func C(cur realm) {
	run(func() { set4() })
}

// @ ensures result != 4
func G(cur realm) int { return g }
