package uob152

// @ use "chain/banker"

import (
	"chain"
	"chain/banker"
)

var calls int64

type mine struct{}

func (mine) GetCoins(addr address) chain.Coins {
	return nil
}
func (mine) GetCoin(addr address, denom string) int64         { calls++; return calls }
func (mine) TotalCoin(denom string) int64                     { return 0 }
func (mine) SendCoins(from, to address, amt chain.Coins)      {}
func (mine) IssueCoin(addr address, denom string, amt int64)  {}
func (mine) RemoveCoin(addr address, denom string, amt int64) {}

// @ requires acc(Bank())
// @ ensures  acc(Bank())
// @ ensures  result
func Same(addr address) bool {
	var b banker.Banker = mine{}
	return b.GetCoin(addr, "ugnot") == b.GetCoin(addr, "ugnot")
}
