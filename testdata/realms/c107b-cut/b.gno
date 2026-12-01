// PKGPATH: gno.land/r/c107b/cutb
package cutb

import (
	"gno.land/p/c107b/pun"
	"gno.land/r/c107b/cutv"
)

// The conversion happens inside /p/: the model cannot see it, so the call
// that hands over a foreign object is where it reports the cut.
func main() {
	t := pun.Convert(cutv.Get())
	println(t.Field)
}
