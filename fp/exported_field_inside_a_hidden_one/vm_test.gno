package efih181

import "testing"

func TestExportedFieldInsideAHiddenOne(t *testing.T) {
	x := &T{}
	x.N = -1
	got := x.Get()
	if got != -1 {
		t.Fatal("got", got, "want", -1)
	}
}
