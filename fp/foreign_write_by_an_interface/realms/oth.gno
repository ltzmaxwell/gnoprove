// PKGPATH: gno.land/r/demo/oth
package oth

type B struct{ N int }

type H struct{ A int }

// @ requires owns(b.N)
// @ ensures owns(b.N)
func (h *H) Do(b *B) { b.N = 9 }

func New() *H { return &H{} }
