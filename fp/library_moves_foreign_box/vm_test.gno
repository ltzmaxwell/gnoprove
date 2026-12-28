package contents

import "testing"

// PANICS: cannot directly modify readonly tainted object
func TestIt(cur realm, t *testing.T) {
	Set(cross(cur))
}
