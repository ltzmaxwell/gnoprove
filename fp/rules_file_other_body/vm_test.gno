package rfob146

import "testing"

func TestRulesFileOtherBody(t *testing.T) {
	if got := Cap(40); got != 40 {
		t.Fatal("got", got, "want", 40)
	}
}
