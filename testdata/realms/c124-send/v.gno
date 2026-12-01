// PKGPATH: gno.land/r/gnoprove/realms/c124send
// A RealmSend banker sending from the realm itself moves the ledger.
package c124send

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires coinbal(cur.Address(), "ugnot") >= 10
// @ requires to != cur.Address()
// @ ensures coinbal(to, "ugnot") == old(coinbal(to, "ugnot")) + 10
func Send(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 10}})
}
