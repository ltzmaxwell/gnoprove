package bankersliceoracle

import (
	"chain/banker"
	"testing"
)

func TestBankerGetCoinsSliceContract(t *testing.T) {
	b := banker.NewReadonlyBanker()
	addr := address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	// assume func (b banker.Banker) GetCoins(addr address) chain.Coins
	//   ensures ownsAll(result) && len(result) >= 0 && len(result) <= cap(result)
	//   raw ensures res0.slice_off >= 0
	if cs := b.GetCoins(addr); len(cs) < 0 || len(cs) > cap(cs) {
		t.Fatalf("GetCoins bounds: len=%d cap=%d", len(cs), cap(cs))
	}
}
