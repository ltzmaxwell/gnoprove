package oswe

import "testing"

func TestOtherFileWrites(t *testing.T) {
	o := &Outer{}
	Bad(o)
	if got := Look(&o.In); got != 9 {
		t.Fatal("got", got, "want 9")
	}
}
