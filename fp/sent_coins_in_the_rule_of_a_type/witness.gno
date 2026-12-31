// PKGPATH: gno.land/r/demo/sentcoinsintheruleofatype
package sentcoinsintheruleofatype

import (
	"chain/banker"
	"chain/runtime/unsafe"
)

// @ use "chain/banker"

var _ = banker.NewReadonlyBanker

type T struct{ n int64 }

// @ invariant T(r): r.n == 0 || r.n == originSend().AmountOf("ugnot")

func New() *T { return &T{unsafe.OriginSend().AmountOf("ugnot")} }

// @ ensures result
func (t *T) F() bool { return t.n == 0 || t.n == unsafe.OriginSend().AmountOf("ugnot") }
