// PKGPATH: gno.land/r/gnoprove/realms/t199shadownameline
// T199 fix 5: a non-raw verbatim function whose name starts on the next
// line is the author's declaration too.
package t199shadownameline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
function
  originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
