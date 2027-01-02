// PKGPATH: gno.land/r/gnoprove/realms/t199shadowlookalike
// T199 fix 7 F3 control: a `//` comment and a string that only look like a
// ghost block are not one, so originCaller stays unbound and the model reads.
package t199shadowlookalike

import "chain/runtime/unsafe"

// @ use "std/realm"

// only a comment: `/*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/`
var s = "/*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/"

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
	_ = s
}
