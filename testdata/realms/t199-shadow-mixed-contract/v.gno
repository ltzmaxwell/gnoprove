// PKGPATH: gno.land/r/gnoprove/realms/t199shadowmixedcontract
// T199 fix 6 F2: a `function` after a `contract` in one non-raw block is
// its own declaration, emitted and registered, never treated as a clause.
package t199shadowmixedcontract

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
contract C(a int) int
function originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
