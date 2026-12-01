// PKGPATH: gno.land/r/c107b/cutv
package cutv

import "gno.land/p/c107b/pun"

// Get hands out a /p/ object that may be this realm's, so a conversion can
// only be checked at run time.
var box = pun.New()

func Get() *pun.Immutable { return box }
