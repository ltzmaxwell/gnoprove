package rfcfv144

import "testing"

func TestRulesFileConstantForVariable(t *testing.T) {
	if got := Cap(40); got != 40 {
		t.Fatal("got", got, "want", 40)
	}
}
