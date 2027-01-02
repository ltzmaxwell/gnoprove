// PKGPATH: gno.land/r/startrulebody
package startrulebody

// @ invariant T(t): t.x >= 0
type T struct{ x int }

func (t T) F() int {
	s := 0
	// @ invariant s >= 0
	for i := 0; i < 3; i++ {
		s = t.x
	}
	return s
}

var v = T{-7}.F()

func Show() int { return v }
