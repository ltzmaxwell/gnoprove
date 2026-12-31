package balfloor

import (
	"chain"
	"testing"
)

func TestHeld(cur realm, t *testing.T) {
	Check(cross(cur))
	testing.IssueCoins(vault, chain.Coins{{"ugnot", 5}})
	e, n := Held()
	if !e || n != 5 {
		t.Fatal("got", e, n, "want true 5")
	}
}
