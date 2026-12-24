package mixedowners

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestLibraryMethodMixedOwners(cur realm, t *testing.T) {
	Set(cross(cur))
}
