package hookscall

import (
	"testing"

	"gno.land/p/demo/fixedhooks"
)

// PANICS: cannot directly modify readonly tainted object
func TestLibraryStateByCallback(cur realm, t *testing.T) {
	r := &fixedhooks.Reg{}
	r.Add(func(b *fixedhooks.Box) { b.V = 2 })
	RunAll(cross(cur), r)
}
