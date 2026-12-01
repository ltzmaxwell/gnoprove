// PKGPATH: gno.land/r/gnoprove/realms/t199shadowmixedpred
// T199 fix 6 F2: a `function` after a `predicate` in one non-raw block is
// its own declaration, emitted and registered, never absorbed.
package t199shadowmixedpred

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
predicate P(x int) { x > 0 }
function originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
