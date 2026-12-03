package p

import "testing"

func TestReassignIsNotTen(t *testing.T) {
	a := [2]int{}
	b := [2]int{}
	if got := Reassign(&a, &b); got == 10 {
		t.Fatal("Reassign returned the claimed 10")
	}
}
