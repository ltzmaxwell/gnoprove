// PKGPATH: gno.land/r/gnoprove/realms/t199shadowcontractname
// T199 fix 6 F4: a contract named a model word is the author's declaration;
// a call to it is refused, never expanded to the frame model.
package t199shadowcontractname

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@
contract originCaller(a int) int
@*/

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller(0) == 0
	_ = a
}
