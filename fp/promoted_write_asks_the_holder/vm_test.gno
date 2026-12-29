package account

import (
	"testing"

	"gno.land/r/demo/bank"
)

// PANICS: cannot directly modify readonly tainted object
func TestIt(cur realm, t *testing.T) {
	Set(cross(cur), bank.Get())
}
