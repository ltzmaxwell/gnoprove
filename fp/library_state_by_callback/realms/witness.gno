// PKGPATH: gno.land/r/demo/hookscall
package hookscall

import "gno.land/p/demo/fixedhooks"

// A harmless function of the same type: it is not the only one Run may call.
func Look(cur realm) { fixedhooks.Each(func(*fixedhooks.Box) {}) }

func RunAll(cur realm, r *fixedhooks.Reg) { r.Run() }
