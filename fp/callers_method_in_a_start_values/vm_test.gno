// PKGPATH: gno.land/r/demo/svcm
package svcmcall

// PANICS: cannot directly modify readonly tainted object

import (
	"testing"

	"gno.land/p/demo/svcm"
)

func TestF(t *testing.T) {
	t.Fatal("F1 returned", svcm.F1())
}
