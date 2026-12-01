// PKGPATH: gno.land/r/t287a/banker
package bankerrun

import (
	"chain"
	"chain/banker"
)

func F(b banker.Banker, from, to address, amt chain.Coins) { b.SendCoins(from, to, amt) }

func main(cur realm) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	from := cur.Address()
	to := address("g1l5zpx6rkjgnmauvtv2yav8t0wwgr739t5g7ry5")
	F(b, from, to, chain.Coins{{Denom: "ugnot", Amount: -1}})
}
