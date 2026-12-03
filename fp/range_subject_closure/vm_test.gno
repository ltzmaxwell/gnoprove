package a

import "testing"

func TestCloIsThree(t *testing.T) {
	if got := Clo(); got != 3 {
		t.Fatal("Clo returned", got, "want 3")
	}
}
