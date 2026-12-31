package foreignobjectunderanameusedtwice

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestVM(cur realm, t *testing.T) {
	NameClash(cross(cur))
}
