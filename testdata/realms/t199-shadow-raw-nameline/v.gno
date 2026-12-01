// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawnameline
// T199 fix 5: Viper ignores whitespace, so a raw top-level function whose
// name starts on the next line is the author's declaration.
package t199shadowrawnameline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw
function
  originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
