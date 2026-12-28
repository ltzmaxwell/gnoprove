package uiatz

import "testing"

func TestText(t *testing.T) {
	if got := F(); got != "(unfolding(a, b))" {
		t.Fatal("got", got, "want", "(unfolding(a, b))")
	}
}
