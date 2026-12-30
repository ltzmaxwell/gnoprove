// PKGPATH: gno.land/r/demo/localfunctionbreaksapromise

// @ invariant g != 4
package localfunctionbreaksapromise

var g int

func C(cur realm) {
	f := func() { g = 4 }
	f()
}

// @ ensures result != 4
func G(cur realm) int { return g }
