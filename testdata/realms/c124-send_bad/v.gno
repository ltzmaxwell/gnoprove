// PKGPATH: gno.land/r/gnoprove/realms/c124sendbad
// SendCoins from an address that is not the bankers realm must fail.
package c124sendbad

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

func Send(cur realm, from address, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(from, to, chain.Coins{{"ugnot", 10}})
}
