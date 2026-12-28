package ibir

import "chain/banker"

// @ use "chain/banker"

// @ invariant owns(Bank()) && ugnot(vault) >= owed
var vault address
var owed int64

func init(cur realm) { vault = cur.Address() }

func Owe() { owed = banker.NewReadonlyBanker().GetCoin(vault, "ugnot") }

// @ ensures result
func Covered() bool { return banker.NewReadonlyBanker().GetCoin(vault, "ugnot") >= owed }

func Give(cur realm) (r any) { r = banker.NewBanker(banker.BankerTypeRealmSend, cur); return }
