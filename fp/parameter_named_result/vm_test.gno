package pnrs

import "testing"

func TestParameterNamedResult(t *testing.T) {
	a, _ := F(5)
	if got := a; got != -7 {
		t.Fatal("got", got, "want", -7)
	}
}
