// PKGPATH: gno.land/r/gnoprove/realms/c125originsend
// The origin-send banker: the realm that is the user's callee spends the
// transaction's carried ugnot, bounded cumulatively by originSend().
package c125originsend

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires cur.Previous().IsUserCall()
// @ requires originSend().AmountOf("ugnot") >= 100
// @ ensures acc(Bank())
// @ ensures originSpent("ugnot") == 100
func Send(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 100}})
}
