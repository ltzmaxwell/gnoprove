// PKGPATH: gno.land/r/gnoprove/realms/t199shadowswitch
// T199 F1a: a type-switch binding named originCaller is the author's
// function value, not the frame model. Read as the frame model the assert
// below is trivially true; the binding is whatever v held.
package t199shadowswitch

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm, v any) {
	cross(cur)
	a := unsafe.OriginCaller()
	switch originCaller := v.(type) {
	case func() address:
		_ = originCaller
		_ = a
		// @ assert originCaller() == a
	}
}
