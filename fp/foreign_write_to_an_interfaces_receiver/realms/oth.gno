// PKGPATH: gno.land/r/demo/oth
package oth

type H struct{ A int }

// @ requires owns(h.A)
// @ ensures owns(h.A)
func (h *H) Put() { h.A = 9 }
