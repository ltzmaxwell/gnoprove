package foreignobjectinalibraryinnercell

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestVM(cur realm, t *testing.T) {
	LibInner(cross(cur))
}
