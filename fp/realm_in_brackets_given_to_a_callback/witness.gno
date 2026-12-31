// PKGPATH: gno.land/r/demo/realminbracketsgiventoacallback
package realminbracketsgiventoacallback

import (
	"chain/banker"
)

// @ use "chain/banker"

// @ invariant owns(Bank()) && ugnot(vault) >= owed
var vault address
var owed int64

func init(cur realm) { vault = cur.Address() }

func Owe() { owed = banker.NewReadonlyBanker().GetCoin(vault, "ugnot") }

// @ ensures result
func Covered() bool { return banker.NewReadonlyBanker().GetCoin(vault, "ugnot") >= owed }

func Give(cur realm, f func(int, realm)) { f(0, (cur)) }
