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

func PayOut(cur realm, to address, amount int64) {
	if cur.Address() != vaultAddr {
		panic("wrong realm")
	}
	if to == vaultAddr || amount <= 0 || amount > owed {
		panic("invalid payout")
	}
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	// BUG: sends ugnot out of the realm without reducing `owed`, breaking backing invariant!
	b.SendCoins(vaultAddr, to, chain.Coins{{"ugnot", amount}})
}
