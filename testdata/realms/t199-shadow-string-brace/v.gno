// PKGPATH: gno.land/r/gnoprove/realms/t199shadowstringbrace
// T199 fix 7 F2: a brace inside a string literal is not a brace, so the
// contract's depth closes and the following `function` is its own declaration.
package t199shadowstringbrace

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
contract C(s string) bool
  ensures s == "{" || s == "x"
function originCaller(): Seq[Int] { Seq[Int]() }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
