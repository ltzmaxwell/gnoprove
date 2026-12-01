// PKGPATH: gno.land/r/demo/main

package main

import "gno.land/r/demo/alice"

func Exec(cur realm) {
	alice.Run(cross(cur))
}
