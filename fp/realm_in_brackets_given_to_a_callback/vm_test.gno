package realminbracketsgiventoacallback

import (
	"chain"
	"chain/banker"
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	testing.IssueCoins(vault, chain.NewCoins(chain.NewCoin("ugnot", 100)))
	Owe()
	Give(cross(cur), func(_ int, r realm) {
		banker.NewBanker(banker.BankerTypeRealmSend, r).SendCoins(r.Address(), "g1thief", chain.NewCoins(chain.NewCoin("ugnot", 60)))
	})
	if got := Covered(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
