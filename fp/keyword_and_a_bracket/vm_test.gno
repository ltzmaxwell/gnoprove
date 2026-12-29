package kaab143

import "testing"

func TestKeywordAndABracket(t *testing.T) {
	if got := add(); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
