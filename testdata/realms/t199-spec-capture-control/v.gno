// PKGPATH: gno.land/r/gnoprove/realms/t199speccapturecontrol
// T199 fix 4 control: the same literal-spec reference to a name that is not
// a model word is the author's value, never the frame model.
package t199speccapturecontrol

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm, myOrigin func() []int) {
	cross(cur)
	a := unsafe.OriginCaller()
	f := func() {
		// @ assert myOrigin() == myOrigin()
		_ = a
	}
	f()
	_ = a
}
