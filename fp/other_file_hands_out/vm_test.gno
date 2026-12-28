package ofhoz

import "testing"

func TestOutsiderCounts(t *testing.T) {
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/x/user"))
	Get().Last.Next()
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
