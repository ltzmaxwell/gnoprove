package s

import "testing"

func TestPtrElemIsNine(t *testing.T) {
	x, y, z := 1, 2, 3
	if got := PtrElem(&x, &y, &z); got != 9 {
		t.Fatal("PtrElem returned", got, "want 9")
	}
}
