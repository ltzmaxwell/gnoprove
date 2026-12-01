// PKGPATH: gno.land/r/gnoprove/realms/c125coinsvar
// A Coins literal with one variable amount still states exactly when the
// coins are valid: every denom is constant and sorted, so the amount decides.
package c125coinsvar

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires cur.Previous().IsUserCall()
// @ requires originSend().AmountOf("ugnot") >= amount
// @ requires amount > 0
// @ ensures acc(Bank())
// @ ensures originSpent("ugnot") == amount
func Send(cur realm, to address, amount int64) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", amount}})
}
