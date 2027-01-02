// PKGPATH: gno.land/r/demo/svcv
package svcvcall

// PANICS: illegal conversion of readonly or externally stored value

import (
	"testing"

	"gno.land/p/demo/svcv"
)

func TestF(t *testing.T) {
	t.Fatal("F1 returned", svcv.F1())
}
