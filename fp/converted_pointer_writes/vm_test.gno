package cpwz

import "testing"

func TestSetThroughU(t *testing.T) {
	x := &T{}
	x.U().Set()
	if got := x.Look(); got != 3 {
		t.Fatal("got", got, "want 3")
	}
}
