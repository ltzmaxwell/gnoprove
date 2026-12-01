// PKGPATH: gno.land/r/gnoprove/realms/t199switchcontrol
// T199 control: a type-switch binding not named after a model word stays an
// honest undeclared call, exactly as it did before the gate.
package t199switchcontrol

import "chain/runtime/unsafe"

func Check(cur realm, v any) {
	cross(cur)
	a := unsafe.OriginCaller()
	switch g := v.(type) {
	case func() address:
		_ = g
		_ = a
		// @ assert g() == a
	}
}
