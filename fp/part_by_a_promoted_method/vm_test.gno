package partpromoted

import "testing"

func TestVM(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/demo/other"))
	Kept.SetN(5)
	if got := Read(cross(cur)); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
