// PKGPATH: gno.land/r/gnoprove/realms/t199shadowf10multiline
// T199 fix 10 F10: the block closes at the lexer's first `*/` -- here the one
// after `//` -- so the later `@*/` is refused, not folded over and dropped.
package t199shadowf10multiline

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
// */ /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
