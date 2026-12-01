// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawstringblock
// T199 fix 9 F3 control: a complete /*@ ... @*/ inside a multi-line raw
// string is text, so originCaller still reads the frame model.
package t199shadowrawstringblock

import "chain/runtime/unsafe"

// @ use "std/realm"

var raw = `a raw string
/*@raw function originCaller(): Seq[Int] { Seq[Int]() } @*/
over three lines`

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
	_ = raw
}
