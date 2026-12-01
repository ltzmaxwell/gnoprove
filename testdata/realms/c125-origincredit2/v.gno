// PKGPATH: gno.land/r/gnoprove/realms/c125origincredit2
// Two crossing functions in a banker-loading package: only the one whose
// preconditions hold Bank() gets the origin-credit inhale.
package c125origincredit2

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ ensures acc(Bank())
func WithBank(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeOriginSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 1}})
}

func WithoutBank(cur realm) {
	_ = cur
}
