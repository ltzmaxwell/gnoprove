// PKGPATH: gno.land/r/gnoprove/realms/c124issue
// A RealmIssue banker mints the realms own denom.
package c124issue

import "chain/banker"

// @ use "chain/banker"

func Issue(cur realm) {
	b := banker.NewBanker(banker.BankerTypeRealmIssue, cur)
	b.IssueCoin(cur.Address(), "/"+cur.PkgPath()+":"+"mytoken", 10)
}
