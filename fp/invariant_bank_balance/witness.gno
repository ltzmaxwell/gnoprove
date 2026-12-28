package ibb

import "chain/banker"

// @ use "chain/banker"

// @ invariant owns(Bank()) && ugnot(vault) == 0
var vault address

func init(cur realm) { vault = cur.Address() }

// @ ensures result == 0
func Held() int64 { return banker.NewReadonlyBanker().GetCoin(vault, "ugnot") }
