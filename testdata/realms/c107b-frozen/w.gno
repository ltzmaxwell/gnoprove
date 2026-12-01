// PKGPATH: gno.land/r/c107b/frozenw
package frozenw

import "gno.land/p/c107b/frozenhelper"

// A method called on frozen state and writing its receiver writes /p/ state.
func main() {
	p := frozenhelper.Current
	p.Touch()
}
