// PKGPATH: gno.land/r/gnoprove/realms/c124issuebad
// IssueCoin of a denom without the realms prefix must fail.
package c124issuebad

import "chain/banker"

// @ use "chain/banker"

func Issue(cur realm) {
	b := banker.NewBanker(banker.BankerTypeRealmIssue, cur)
	b.IssueCoin(cur.Address(), "mytoken", 10)
}
