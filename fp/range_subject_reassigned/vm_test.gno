package p

import "testing"

func TestP2IsThree(t *testing.T) {
	b := &B{S: []int{0, 0, 0}}
	if got := P2(b); got != 3 {
		t.Fatal("P2 returned", got, "want 3")
	}
}
