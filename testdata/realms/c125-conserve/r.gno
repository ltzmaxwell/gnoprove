// PKGPATH: gno.land/r/gnoprove/realms/c125conserverb
// The callee realm forwards half of what A paid it. It may move coins only
// through its own banker from its own address, so A+B+C is conserved.
package c125conserverb

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires b == cur.Address()
// @ requires a != b && c != b && a != c
// @ requires coinbal(b, "ugnot") >= 5
// @ ensures acc(Bank())
// @ ensures coinbal(a, "ugnot") + coinbal(b, "ugnot") + coinbal(c, "ugnot") == old(coinbal(a, "ugnot") + coinbal(b, "ugnot") + coinbal(c, "ugnot"))
func Receive(cur realm, a address, b address, c address) {
	bnk := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	bnk.SendCoins(cur.Address(), c, chain.Coins{{"ugnot", 5}})
}
