package promotedpoin

import "testing"

func TestX(t *testing.T) {
	if !F(A{}) || any(A{}.P) == nil {
		t.Fatal()
	}
}
