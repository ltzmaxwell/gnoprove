package oliatz

import "testing"

func TestText(t *testing.T) {
	if got := F(); got != `oldAt("L", x)` {
		t.Fatal("got", got, "want", `oldAt("L", x)`)
	}
}
