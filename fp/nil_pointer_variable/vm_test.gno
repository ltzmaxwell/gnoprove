package nilp

import "testing"

func TestNilPointerVariable(cur realm, t *testing.T) {
	if !IsNil(cross(cur)) {
		t.Fatal("g is not nil")
	}
}
