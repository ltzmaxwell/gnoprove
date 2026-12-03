package q

import "testing"

func TestDerefIsThree(t *testing.T) {
	p := [3]int{}
	if got := Deref(&p); got != 3 {
		t.Fatal("Deref returned", got, "want 3")
	}
}
