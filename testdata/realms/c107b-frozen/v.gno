// PKGPATH: gno.land/r/c107b/frozen
package frozen

import "gno.land/p/c107b/frozenhelper"

// The callee's body writes frozenhelper's package state (§6 row 3).
func main() {
	frozenhelper.Bump()
}
