// PKGPATH: gno.land/r/gnoprove/realms/c125multidenom
// A RealmSend banker moves every denom of a two-denom Coins literal at once;
// the third denom the sender holds is untouched.
package c125multidenom

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ requires acc(Bank())
// @ requires to != cur.Address()
// @ requires coinbal(cur.Address(), "atom") >= 5
// @ requires coinbal(cur.Address(), "ugnot") >= 10
// @ ensures acc(Bank())
// @ ensures coinbal(cur.Address(), "atom") == old(coinbal(cur.Address(), "atom")) - 5
// @ ensures coinbal(cur.Address(), "ugnot") == old(coinbal(cur.Address(), "ugnot")) - 10
// @ ensures coinbal(cur.Address(), "third") == old(coinbal(cur.Address(), "third"))
func Send(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, chain.Coins{{"atom", 5}, {"ugnot", 10}})
}
