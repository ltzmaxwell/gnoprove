package handedfunctionbreaksapromise

import "testing"

func TestVM(cur realm, t *testing.T) {
	C(cross(cur))
	if got := G(cross(cur)); got != 4 {
		t.Fatalf("got %d", got)
	}
}
