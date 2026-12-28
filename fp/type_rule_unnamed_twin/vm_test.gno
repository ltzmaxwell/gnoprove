package trut138

import "testing"

func TestTypeRuleUnnamedTwin(t *testing.T) {
	var x T = Raw()
	if got := Look(&x); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
