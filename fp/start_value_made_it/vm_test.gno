// PKGPATH: gno.land/r/demo/svmit
package svmitcall

// PANICS: cannot directly modify readonly tainted object

import (
	"testing"

	"gno.land/p/demo/svmit"
)

func TestF(t *testing.T) {
	t.Fatal("F returned", svmit.F())
}
