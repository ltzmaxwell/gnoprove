package ibb

import (
	"chain"
	"testing"
)

func TestHeldAfterDeposit(cur realm, t *testing.T) {
	testing.IssueCoins(vault, chain.Coins{{"ugnot", 5}})
	if got := Held(); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
