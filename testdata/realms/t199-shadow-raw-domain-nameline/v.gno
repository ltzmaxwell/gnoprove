// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawdomainnameline
// T199 fix 5: a raw domain member whose name starts on the next line is
// unqualified-callable, so the model word never expands over it.
package t199shadowrawdomainnameline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw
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
