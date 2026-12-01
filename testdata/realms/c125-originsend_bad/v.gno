// PKGPATH: gno.land/r/gnoprove/realms/c125originsendbad
// The same origin-send realm, but the message carries only 50 ugnot: the
// 100-ugnot spend is over the transaction's bound.
package c125originsendbad

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires coinbal(cur.Address(), "ugnot") >= 100
// @ requires cur.Previous().IsUserCall()
// @ requires originSend().AmountOf("ugnot") >= 50
// @ ensures acc(Bank())
// @ ensures originSpent("ugnot") == 100
func Send(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 100}})
}
