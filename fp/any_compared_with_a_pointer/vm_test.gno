package anycomparedw

import "testing"

func TestX(t *testing.T) {
	var p, q *T
	if F(p, q) == (any(p) != q) {
		t.Fatal()
	}
}
