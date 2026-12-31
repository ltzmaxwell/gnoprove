// PKGPATH: gno.land/r/demo/sentcoinsbehindaghostfunction
package sentcoinsbehindaghostfunction

import (
	"chain/banker"
	"chain/runtime/unsafe"
)

// @ use "chain/banker"

var _ = banker.NewReadonlyBanker

var n int64

// @ invariant n == 0 || n == originSend().AmountOf("ugnot")

func Set() { n = unsafe.OriginSend().AmountOf("ugnot") }

// @ ensures result
func F() bool { return n == 0 || n == unsafe.OriginSend().AmountOf("ugnot") }
