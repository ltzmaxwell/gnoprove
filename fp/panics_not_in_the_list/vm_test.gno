package pnil172

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestPanicsNotInTheList(cur realm, t *testing.T) {
	for i, f := range []func(){Method, Left, Right, Same, SameInside, Switch, Count, Defer, Goto, Range} {
		total = 0
		Do(cross(cur), calm.V{F: f})
		if got := Total(); got != 5 {
			t.Fatal("case", i, "got", got, "want", 5)
		}
	}
}
