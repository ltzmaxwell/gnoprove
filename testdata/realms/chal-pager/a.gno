// PKGPATH: gno.land/r/gnoprove/realms/chalpagera

// Wrong stamp: GetPage runs under the pager's realm (borrow rule #2), so the
// fresh *Page is V-stamped, but the library-allocation rule stamps it with A.
package chalpagera

import v "gno.land/r/gnoprove/realms/chalpagerv"

func Touch(cur realm) {
	page := v.Pager().GetPage(1)
	page.PageNumber = 7
}
