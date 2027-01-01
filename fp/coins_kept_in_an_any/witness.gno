package coinskeptinanany

import "chain"

// @ use "chain/origsend"

var keep any

func Get() any { return keep }

// @ ensures result == result2
func B(f func()) (int64, int64) {
	c := chain.Coins{chain.NewCoin("ugnot", 5)}
	keep = c
	x := c.AmountOf("ugnot")
	f()
	y := c.AmountOf("ugnot")
	return x, y
}
