package csbae165

import (
	"testing"

	"chain"
)

func TestCoinsSpentBeforeAnEntry(cur realm, t *testing.T) {
	self := chain.PackageAddress("gno.land/r/csbae165")
	testing.IssueCoins(self, chain.Coins{{"ugnot", 10}})
	testing.SetRealm(testing.NewUserRealm("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"))
	testing.SetOriginSend(chain.Coins{{"ugnot", 10}})
	if user, got := F(cross(cur), "g1rrdfuzrlktfz3zfsj0sggmaw4y4eazkl9d2j0h"); !user || got {
		t.Fatal("got", user, got, "want", true, false)
	}
}
