package cbhw186

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestCallbackWithAContractHalfway(cur realm, t *testing.T) {
	for i, f := range []func(){Stops, Writes} {
		total = 0
		Do(cross(cur), calm.V{F: f})
		if got := Total(); got != 5 {
			t.Fatal("case", i, "got", got, "want", 5)
		}
	}
}
