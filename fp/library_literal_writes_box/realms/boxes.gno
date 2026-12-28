// PKGPATH: gno.land/r/demo/boxes
package boxes

import "gno.land/p/demo/hold"

var box = &hold.Box{V: 1}

func Get() *hold.Box { return box }
