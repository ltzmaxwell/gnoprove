// PKGPATH: gno.land/r/gnoprove/realms/c124previous
// NewBanker(RealmSend, cur.Previous()) must fail: the banker can only
// be minted for the current realm (frameOf(rlm) == top).
package c124previous

import "chain/banker"

// @ use "chain/banker"

func Previous(cur realm) { bankersend := banker.NewBanker(banker.BankerTypeRealmSend, cur.Previous())
_ = bankersend
}
