// PKGPATH: gno.land/r/test
package test

import "chain/runtime"

// @ requires cur.IsCurrent()
// @ ensures  cur.IsCurrent()
func main(cur realm) {
	println(runtime.ChainDomain())
}

// Output:
// gno.land

// Realm:
// finalizerealm["gno.land/r/test"]
