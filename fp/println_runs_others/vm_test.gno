package pro171

import (
	"testing"

	"gno.land/p/demo/calme"
)

func TestPrintlnRunsOthers(cur realm, t *testing.T) {
	Do(cross(cur), calme.S{F: Set})
	if got := Total(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
