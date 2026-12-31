// PKGPATH: gno.land/r/demo/halfwayembeddedpointerclearedbyamethod
package halfwayembeddedpointerclearedbyamethod

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

type E struct{ n string }

type H struct{ *E }

// @ requires h != nil && owns(h.E)
// @ ensures owns(h.E) && h.E == nil
func (h *H) clr() { h.E = nil }

func Set() {
	h := H{&E{"a"}}
	_ = h.n
	h.clr()
	total = 5
	_ = h.n
	total = 0
}
