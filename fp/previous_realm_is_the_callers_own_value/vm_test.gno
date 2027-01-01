package previousrealmisthecallersownvalue

import "testing"

func TestVM(cur realm, t *testing.T) {
	if Same(cross(cur)) {
		t.Error("the VM now hands a callee the caller's own realm value")
	}
	if Current(cross(cur)) {
		t.Error("a callee's previous realm is current in its caller")
	}
}
