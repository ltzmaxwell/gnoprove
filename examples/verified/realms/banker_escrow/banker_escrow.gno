// PKGPATH: gno.land/r/gnoprove/verified/bankerescrow
package bankerescrow

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

// @ invariant owns(Bank()) && owed >= 0 && owed <= ugnot(vaultAddr)
var (
	vaultAddr address
	owed      int64
)

func init(cur realm) {
	vaultAddr = cur.Address()
	owed = 0
}

// PayOut sends amount ugnot from the realm's bank balance to `to` and reduces
// `owed` by the same amount, preserving the backing invariant `owed <= ugnot(vaultAddr)`
// and global ugnot supply conservation.
// @ ensures owed == old(owed) - amount
// @ ensures coinTotal("ugnot") == old(coinTotal("ugnot"))
// @ ensures ugnot(to) == old(ugnot(to)) + amount
func PayOut(cur realm, to address, amount int64) {
	if cur.Address() != vaultAddr {
		panic("wrong realm")
	}
	if to == vaultAddr || amount <= 0 || amount > owed {
		panic("invalid payout")
	}
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(vaultAddr, to, chain.Coins{{"ugnot", amount}})
	owed -= amount
}
