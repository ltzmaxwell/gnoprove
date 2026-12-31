package exportedtreechangedwhileafunctionruns

import "testing"

func TestVM(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/demo/other"))
	if got := F(cross(cur), func() { T.Set("a", "x") }); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
