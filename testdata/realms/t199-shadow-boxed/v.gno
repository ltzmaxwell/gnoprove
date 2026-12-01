// PKGPATH: gno.land/r/gnoprove/realms/t199shadowboxed
// T199 fix 3a: a local moved into a heap cell by & is the author's function
// value, not the frame model. Read as the frame model the assert is a
// tautology; the literal returns "".
package t199shadowboxed

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	originCaller := func() address { return address("") }
	p := &originCaller
	// @ assert originCaller() == a
	_ = p
	_ = a
}
