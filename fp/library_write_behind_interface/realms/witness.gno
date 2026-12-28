// PKGPATH: gno.land/r/demo/iface
package iface

import "gno.land/r/demo/boxes"

func Set(cur realm) {
	r := boxes.Get()
	r.Do()
}
