package aipl187

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestAppendInPlaceHalfway(cur realm, t *testing.T) {
	for i, f := range []func(){Bad} {
		xs = []int{0}
		Do(cross(cur), calm.V{F: f})
		if got := Total(); got != 5 {
			t.Fatal("case", i, "got", got, "want", 5)
		}
	}
}
