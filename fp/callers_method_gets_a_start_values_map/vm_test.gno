// PKGPATH: gno.land/r/demo/svmp
package svmpcall

// PANICS: cannot directly modify readonly tainted object

import (
	"testing"

	"gno.land/p/demo/svmp"
)

func TestF(t *testing.T) {
	t.Fatal("F1 returned", svmp.F1())
}
