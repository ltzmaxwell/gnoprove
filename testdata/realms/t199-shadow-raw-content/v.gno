// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawcontent
// T199 fix 5: a raw block whose marker line and closer carry content is
// emitted and registered, never silently dropped.
package t199shadowrawcontent

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw domain Origin {
function originCaller(): Seq[Int]
axiom empty { originCaller() == Seq[Int]() }
} @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
