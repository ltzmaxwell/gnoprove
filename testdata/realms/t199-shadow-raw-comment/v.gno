// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawcomment
// T199 fix 3b: a `//` comment's brace in a raw block must not hide the
// declaration; reading the name as the frame model proves a different
// function.
package t199shadowrawcomment

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@raw
// a comment with a brace { that must not count
function originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
