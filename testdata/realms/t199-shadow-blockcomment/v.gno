// PKGPATH: gno.land/r/gnoprove/realms/t199shadowblockcomment
// T199 fix 7 F3: a `//` inside an earlier block comment on the line must not
// hide a real /*@ block after it.
package t199shadowblockcomment

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /* see http://example.com/x */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
