// PKGPATH: gno.land/r/gnoprove/realms/t199shadowmidline
// T199 fix 6 F3: a ghost block that starts after code on its line is a
// block: parsed, emitted and registered, never silently dropped.
package t199shadowmidline

import "chain/runtime/unsafe"

// @ use "std/realm"

var pad = 0 /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
