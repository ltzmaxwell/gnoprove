package osap164

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestOthersStopAPanic(cur realm, t *testing.T) {
	Do(cross(cur), calm.V{F: Set})
	if got := Total(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
