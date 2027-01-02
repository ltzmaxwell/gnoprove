// PKGPATH: gno.land/r/rcvsecond
package rcvsecond

// @ invariant T(t): t.x >= 0
type T struct{ x int }

type A = T

// @ ensures result >= 0
func (t T) Get() int { return t.x }

type K struct{ n int }

type L = K

func (k *L) Mk() A { return T{-7} }
