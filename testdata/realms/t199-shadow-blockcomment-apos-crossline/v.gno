// PKGPATH: gno.land/r/gnoprove/realms/t199shadowblockcommentaposcrossline
// T199 fix 8 F3: an apostrophe inside a block comment begun on an earlier
// line must not swallow the real /*@ block after the comment closes.
package t199shadowblockcommentaposcrossline

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /* starts here
it's a pad, see http://example.com/x */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
