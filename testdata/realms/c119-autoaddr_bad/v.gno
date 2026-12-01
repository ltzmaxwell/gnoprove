// PKGPATH: gno.land/r/gnoprove/realms/c119autoaddrbadv
// A pointer variable assigned from another realm's exported function in
// init, then an own method with an inferred owned receiver called on it:
// the cell may hold ext, so no own-var stamp is emitted and the call fails.
package c119autoaddrbadv

import o "gno.land/r/gnoprove/realms/c119autoaddrbado"

type StructB struct{ n int }

// @ requires owns(b.n)
// @ ensures owns(b.n)
func (b *StructB) Set(v int) { b.n = v }

var sb *StructB

func init() {
	sb = o.Ptr()
}

func main() {
	sb.Set(1)
}
