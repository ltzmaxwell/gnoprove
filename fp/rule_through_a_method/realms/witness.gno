// PKGPATH: gno.land/r/demo/rulepred
package rulepred

import "gno.land/p/demo/predbox"

type W struct{ b *predbox.Box }

// @ pure
// @ requires reads(w.b)
// @ ensures result == w.b
func (w *W) B() *predbox.Box { return w.b }

var w = &W{b: &predbox.Box{N: 0}}

// @ invariant w != nil && owns(w.b) && owns(w.B().N) && w.B().N == 0


func Give() *predbox.Box { return w.b }

// @ ensures result == 0
func Read(cur realm) int {
	return w.b.N
}
