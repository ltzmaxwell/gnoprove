// PKGPATH: gno.land/r/gnoprove/realms/c125multidenombad
// The same two-denom RealmSend, but the literal is unsorted (ugnot > atom),
// so SendCoins validity requirement refuses it.
package c125multidenombad

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires to != cur.Address()
// @ requires coinbal(cur.Address(), "ugnot") >= 10
// @ requires coinbal(cur.Address(), "atom") >= 5
// @ ensures acc(Bank())
func Send(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"ugnot", 10}, {"atom", 5}})
}
