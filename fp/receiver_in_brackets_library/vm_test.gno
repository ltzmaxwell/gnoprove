// PKGPATH: gno.land/r/demo/rcvlib
package rcvlibcall

// PANICS: DidUpdate called on external-realm object

import (
	"testing"

	"gno.land/p/demo/rcvlib"
)

func TestF(t *testing.T) {
	t.Fatal("Bad returned", rcvlib.New().Bad())
}
