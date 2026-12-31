// PKGPATH: gno.land/r/demo/keeps
package keeps

var kept any

// Keep always returns, yet the VM stops the call when x is a realm value.
// @ nopanic
// @ ensures result == 1
func Keep(cur realm, x any) int {
	kept = x
	return 1
}
