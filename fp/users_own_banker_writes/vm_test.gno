package uobw152

import "testing"

func TestUsersOwnBankerWrites(t *testing.T) {
	if got := Look("g1"); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
