// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawstringcrossline
// T199 fix 8 F3: the closing backtick of a multi-line raw string must not
// be read as an opener, hiding the real /*@ block after it.
package t199shadowrawstringcrossline

import "chain/runtime/unsafe"

// @ use "std/realm"

var raw = `a raw string
over two lines` /*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
