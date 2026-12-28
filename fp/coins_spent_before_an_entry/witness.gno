package csbae165

import (
	"chain"
	"chain/banker"
	"chain/runtime/unsafe"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ ensures acc(Bank())
// @ ensures cur.Previous().IsUserCall() ==> result
func G(cur realm) bool {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	return b.GetCoin(cur.Address(), "ugnot") >= unsafe.OriginSend().AmountOf("ugnot")
}

// @ requires acc(Bank())
// @ requires coinbal(cur.Address(), "ugnot") >= 10
// @ ensures acc(Bank())
func F(cur realm, to address) (bool, bool) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 10}})
	return cur.Previous().IsUserCall(), G(cur)
}
