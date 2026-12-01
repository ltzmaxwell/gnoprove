// PKGPATH: gno.land/r/gnoprove/realms/t199shadowf10singleline
// T199 fix 10 F10: a plain `*/` on the opener line ends the Go comment, so
// the later real block is not folded in and the declaration is not dropped.
package t199shadowf10singleline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@ // see */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
