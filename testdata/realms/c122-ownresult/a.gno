// PKGPATH: gno.land/r/gnoprove/realms/c122ownresult

package c122ownresult

import writer "gno.land/p/gnoprove/fixtures/ownresultwriter"

// newSlot is the realm's own non-crossing function returning a fresh object:
// T110 infers `ensures owned(result)` for it, so a caller may hand the result
// to a /p/ writer without a write-check failure (T122 round 4).
func newSlot() *writer.Slot {
	return &writer.Slot{}
}

// Call crosses into this realm and hands newSlot's result to a /p/ writer.
func Call(cur realm) {
	s := newSlot()
	writer.Write(s)
}
