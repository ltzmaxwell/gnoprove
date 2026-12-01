// PKGPATH: gno.land/r/gnoprove/realms/t199shadowraw
// T199 F2: a verbatim raw declaration of originCaller is the user's
// function, not the frame model; reading it as the frame model proves a
// claim about a different function.
package t199shadowraw

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
