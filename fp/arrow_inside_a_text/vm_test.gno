package aiat

import "testing"

func TestIsOther(t *testing.T) {
	if got := F(); got != "(implies(a, b))" {
		t.Fatal("got", got, "want the text F returns")
	}
}
