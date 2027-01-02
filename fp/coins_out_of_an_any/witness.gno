// PKGPATH: gno.land/r/coinsoutofanany
package coinsoutofanany

import (
	"chain"
	"chain/runtime/unsafe"
)

// @ use "chain/origsend"

var _ = unsafe.OriginSend

var kept any

func Set(c chain.Coins) { kept = c }

// @ requires cb != nil
// @ ensures result == 0
func F(cb func()) int64 {
	v := kept
	switch v.(type) {
	case chain.Coins:
		a := v.(chain.Coins).AmountOf("ugnot")
		cb()
		return v.(chain.Coins).AmountOf("ugnot") - a
	}
	return 0
}
