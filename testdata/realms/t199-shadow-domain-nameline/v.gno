// PKGPATH: gno.land/r/gnoprove/realms/t199shadowdomainnameline
// T199 fix 5: a non-raw domain member whose name starts on the next line is
// registered as well.
package t199shadowdomainnameline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
domain Origin {
function
  originCaller(): Seq[Int]
axiom empty { originCaller() == Seq[Int]() }
}
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
