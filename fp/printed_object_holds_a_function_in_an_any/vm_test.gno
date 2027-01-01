package printedobjectholdsafunctioninanany

import (
	"testing"

	"gno.land/p/demo/num"
)

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur), num.New(func() { Get().Set("a", "x") })); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
