package purelen

import "testing"

func TestX(t *testing.T) {
	x := New()
	c := *x
	c.Put(5)
	if got := x.Diff(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
