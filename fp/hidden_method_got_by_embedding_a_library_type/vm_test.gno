package hiddenmethodgotbyembeddingalibrarytype

import (
	"testing"

	_ "gno.land/r/demo/evil"
)

// PANICS: cannot directly modify readonly tainted object
func TestVM(cur realm, t *testing.T) { F(cross(cur)) }
