// PKGPATH: gno.land/r/gnoprove/realms/t199shadowblockcommentapos
// T199 fix 7 F3: an odd quote inside an earlier block comment on the line must
// not swallow the real /*@ block after it.
package t199shadowblockcommentapos

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /* it's a pad */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
