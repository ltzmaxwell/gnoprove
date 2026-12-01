// PKGPATH: gno.land/r/gnoprove/realms/t199shadowheadtab
// T199 fix 7 F2: a `function` followed by a TAB starts its own declaration;
// absorbing it as a clause leaves originCaller unregistered and the model wins.
package t199shadowheadtab

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
pure func tw(x int) int { x + x }
function	originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
