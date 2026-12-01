// PKGPATH: gno.land/r/gnoprove/realms/t199shadowcontent
// T199 fix 5: a non-raw block whose marker line and closer carry content is
// emitted and registered too.
package t199shadowcontent

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@ domain Origin {
function originCaller(): Seq[Int]
axiom empty { originCaller() == Seq[Int]() }
} @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
