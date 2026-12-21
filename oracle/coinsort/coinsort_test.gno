package coinsortoracle

import (
	"chain"
	"testing"

	"gno.land/p/leon/coinsort/v0"
)

func TestCoinsortContracts(t *testing.T) {
	cs := chain.Coins{chain.NewCoin("ugnot", 10), chain.NewCoin("uatom", 20)}
	// assume func coinsort.SortByBalance(coins chain.Coins)
	//   requires ownsAll(coins)
	//   ensures  ownsAll(coins) && len(coins) == old(len(coins)) && cap(coins) == old(cap(coins))
	if func() bool { coinsort.SortByBalance(cs); return len(cs) != 2 }() {
		t.Fatal("SortByBalance changed length")
	}
}
