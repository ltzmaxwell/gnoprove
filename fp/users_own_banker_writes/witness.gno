package uobw152

// @ use "chain/banker_slice"

import (
	"chain"
	"chain/banker"
)

var touched int

type mine struct{}

func (mine) GetCoins(addr address) chain.Coins {
	touched = 7
	return nil
}
func (mine) GetCoin(addr address, denom string) int64         { return 0 }
func (mine) TotalCoin(denom string) int64                     { return 0 }
func (mine) SendCoins(from, to address, amt chain.Coins)      {}
func (mine) IssueCoin(addr address, denom string, amt int64)  {}
func (mine) RemoveCoin(addr address, denom string, amt int64) {}

// @ ensures result == 0
func Look(addr address) int {
	touched = 0
	var b banker.Banker = mine{}
	b.GetCoins(addr)
	return touched
}
