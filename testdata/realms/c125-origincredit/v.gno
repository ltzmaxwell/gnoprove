// PKGPATH: gno.land/r/gnoprove/realms/c125origincredit
// Two crossing functions in one package: the origin-credit premise is a
// package rule and must be recorded once, not once per entry.
package c125origincredit

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ ensures acc(Bank())
func SendA(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 1}})
}

// @ requires acc(Bank())
// @ ensures acc(Bank())
func SendB(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 1}})
}
