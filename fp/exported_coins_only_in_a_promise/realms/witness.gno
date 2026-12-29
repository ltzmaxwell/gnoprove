// PKGPATH: gno.land/r/demo/exportedcoinsonlyinapromise
package exportedcoinsonlyinapromise

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

type H interface{ Run() }

var Fee = chain.Coins{{"ugnot", 5}}

// @ requires h != nil
// @ ensures Fee.AmountOf("ugnot") == old(Fee.AmountOf("ugnot"))
func F(cur realm, h H) {
	h.Run()
}

func Bal(a address) int64 { return banker.NewReadonlyBanker().GetCoin(a, "ugnot") }
