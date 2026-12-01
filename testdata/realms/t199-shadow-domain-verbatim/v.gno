// PKGPATH: gno.land/r/gnoprove/realms/t199shadowdomainverbatim
// T199 fix 4: a domain written in a non-raw block registers its members too,
// so the model word never overrides one.
package t199shadowdomainverbatim

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@ domain Origin { function originCaller(): Seq[Int] ; axiom empty { originCaller() == Seq[Int]() } } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
