// PKGPATH: gno.land/r/gnoprove/realms/t199shadowverbatim
// T199 fix 3c: an unrecognised non-raw `function` is passed through, and
// its name registered, so the model word never overrides it.
package t199shadowverbatim

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@ function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
