// PKGPATH: gno.land/r/gnoprove/realms/c124denombad
// An invalid literal denom fails the GetCoin validity check.
package c124denombad

import "chain/banker"

// @ use "chain/banker"

func Read(cur realm) int64 {
	b := banker.NewReadonlyBanker()
	return b.GetCoin(cur.Address(), "UPPERCASE")
}
