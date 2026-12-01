// PKGPATH: gno.land/r/gnoprove/realms/t199shadowdomain
// T199 fix 4: a function declared inside a raw domain is unqualified-callable,
// so it is the author's function, not the frame model.
package t199shadowdomain

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw domain Origin { function originCaller(): Seq[Int] ; axiom empty { originCaller() == Seq[Int]() } } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
