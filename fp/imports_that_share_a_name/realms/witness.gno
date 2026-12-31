// PKGPATH: gno.land/r/demo/importsthatshareaname
package importsthatshareaname

import (
	one "gno.land/p/demo/one/foo"
	foo "gno.land/p/demo/two/foo"
)

var _ foo.N

// @ ensures result == any(foo.T{1})
func F() any { return one.T{1} }
