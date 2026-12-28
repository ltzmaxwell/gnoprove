package rfsr

import "testing"

func TestRulesFileSwapsResults(t *testing.T) {
	y, _ := F(5)
	if got := y; got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
