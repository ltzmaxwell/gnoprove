// PKGPATH: gno.land/r/demo/svwtc
package svwtccall

// PANICS: cannot directly modify readonly tainted object

import (
	"testing"

	"gno.land/p/demo/svwtc"
)

func TestF(t *testing.T) {
	t.Fatal("F returned", svwtc.F())
}
