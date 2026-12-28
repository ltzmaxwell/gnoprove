package rfol144

import "testing"

func TestRulesFileOtherLiteral(t *testing.T) {
	if got := Cap(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
