// PKGPATH: gno.land/r/gnoprove/realms/t199brokenblock
// T199 fix 5: a ghost block closed with `*/` instead of `@*/` is refused,
// never silently dropped.
package t199brokenblock

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw domain Origin { function originCaller(): Seq[Int] } */

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
