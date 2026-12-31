// PKGPATH: gno.land/r/demo/halfwayembeddedpointercleared
package halfwayembeddedpointercleared

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

type E struct{ n string }

type W struct {
	*E
	k string
}

func Set() {
	p := &W{E: &E{"a"}}
	_ = p.n
	p.E = nil
	total = 5
	_ = p.n
	total = 0
}
