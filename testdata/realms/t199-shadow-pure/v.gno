// PKGPATH: gno.land/r/gnoprove/realms/t199shadowpure
// T199 F2: a user-declared pure originCaller is the user's function. Read as
// the frame model the assert below is trivially true; the function returns "".
package t199shadowpure

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
pure func originCaller() address
{ address("") }
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
