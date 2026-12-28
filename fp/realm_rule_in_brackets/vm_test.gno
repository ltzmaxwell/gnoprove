package rrib182

import "testing"

func TestRealmRuleInBrackets(t *testing.T) {
	testing.SetRealm(testing.NewCodeRealm("gno.land/r/x/user"))
	Get().Last.Next()
	got := Look()
	if got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
