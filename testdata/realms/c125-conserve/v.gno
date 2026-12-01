// PKGPATH: gno.land/r/gnoprove/realms/c125conservea
// The caller realm pays 10 ugnot to B, then crosses into B to have it
// forward half onward. The conservation claim lives in B's Receive.
package c125conservea

import (
	"chain"
	"chain/banker"
	b "gno.land/r/gnoprove/realms/c125conserverb"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires coinbal(cur.Address(), "ugnot") >= 10
// @ ensures acc(Bank())
func Send(cur realm, bAddr address, c address) {
	bnk := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	bnk.SendCoins(cur.Address(), bAddr, chain.Coins{{"ugnot", 10}})
	b.Receive(cross(cur), cur.Address(), bAddr, c)
}
