package main

import (
	"chain"
	"chain/banker"
)

// @ nopanic
func F(b banker.Banker, to address, amt chain.Coins) { b.SendCoins(to, to, amt) }

func main() {}
