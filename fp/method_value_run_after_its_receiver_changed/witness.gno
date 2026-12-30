// PKGPATH: gno.land/r/demo/methodvaluerunafteritsreceiverchanged
package methodvaluerunafteritsreceiverchanged

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func Total() int { return total }

type T struct{ n int }

// @ invariant T(x): x.n >= 0

func (t *T) save() { total = t.n }

func F() {
	t := &T{}
	f := t.save
	t.n = -5
	f()
	t.n = 1
}
