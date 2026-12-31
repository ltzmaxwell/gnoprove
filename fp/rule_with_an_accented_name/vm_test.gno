package accented

import "testing"

func TestX(t *testing.T) {
	x := New()
	c := *x
	c.Put("a")
	if got := x.Diff(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
