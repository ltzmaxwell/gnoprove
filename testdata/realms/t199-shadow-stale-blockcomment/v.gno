// PKGPATH: gno.land/r/gnoprove/realms/t199shadowstaleblockcomment
// T199 fix 9 F3: a line-start /*@ inside a multi-line block comment is not
// a block, so the real `/*@raw` after it is not eaten by stale lexer state.
package t199shadowstaleblockcomment

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /* starts
/*@
*/
var q = 0 /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
	_ = q
	_ = pad
}
