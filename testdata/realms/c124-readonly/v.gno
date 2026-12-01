// PKGPATH: gno.land/r/gnoprove/realms/c124readonly
// A readonly banker needs no frame or type check: it can only read.
package c124readonly

import "chain/banker"

// @ use "chain/banker"

func Read(cur realm) int64 {
	b := banker.NewReadonlyBanker()
	return b.GetCoin(cur.Address(), "ugnot")
}
