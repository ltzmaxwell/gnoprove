// PKGPATH: gno.land/r/demo/methodvaluekeepsitsreceiver
package methodvaluekeepsitsreceiver

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func Total() int { return total }

type T struct{ n int }

// @ invariant T(x): x.n >= 0

func (t T) save() { total = t.n }

func F() func() {
	t := T{-5}
	return t.save
}
