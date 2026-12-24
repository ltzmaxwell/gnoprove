// PKGPATH: gno.land/r/demo/boxes
package boxes

import "gno.land/p/demo/pair"

var box = &pair.Box{V: 1}

func Get() *pair.Box { return box }
