package trlki139

import (
	"testing"

	"gno.land/p/demo/hold"
)

func TestTypeRuleLibraryKeepsIt(t *testing.T) {
	var kept *T
	Each(&hold.Box{V: []func(any){func(x any) { kept = x.(*T) }}})
	if got := Look(kept); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
