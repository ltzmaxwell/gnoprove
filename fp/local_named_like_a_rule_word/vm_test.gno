package lnlarw158

import "testing"

func TestLocalNamedLikeARuleWord(t *testing.T) {
	if got := F(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
