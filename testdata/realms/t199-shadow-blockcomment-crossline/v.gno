// PKGPATH: gno.land/r/gnoprove/realms/t199shadowblockcommentcrossline
// T199 fix 8 F3: a block comment begun on an earlier line holds the //
// so the real /*@ block after it is found, not silently dropped.
package t199shadowblockcommentcrossline

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /* starts here
see http://example.com/x */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
