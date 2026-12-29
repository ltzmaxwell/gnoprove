package aipl192

import "testing"

func TestNilMapVariable(t *testing.T) {
	if !IsNil() {
		t.Fatal("m is not nil")
	}
}
