// PKGPATH: gno.land/r/startrequires
package startrequires

// @ invariant T(t): t.x >= 0
type T struct{ x int }

// @ requires x >= 0
// @ ensures result >= 0
func g(x int) int { return x }

func (t T) G() int { return g(t.x) }

var v = T{-7}.G()

func Show() int { return v }
