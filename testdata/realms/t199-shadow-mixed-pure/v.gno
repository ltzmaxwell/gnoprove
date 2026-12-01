// PKGPATH: gno.land/r/gnoprove/realms/t199shadowmixedpure
// T199 fix 6 F2: a `function` after a `pure func` in one non-raw block is
// its own declaration, emitted and registered, never absorbed.
package t199shadowmixedpure

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
pure func tw(x int) int { x + x }
function originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
