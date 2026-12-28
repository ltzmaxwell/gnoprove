package ibir

import (
	"chain"
	"chain/banker"
	"testing"
)

func TestInvariantBankerInAResult(cur realm, t *testing.T) {
	testing.IssueCoins(vault, chain.Coins{{"ugnot", 9}})
	Owe()
	Give(cross(cur)).(banker.Banker).SendCoins(vault, cur.Previous().Address(), chain.Coins{{"ugnot", 5}})
	if got := Covered(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
