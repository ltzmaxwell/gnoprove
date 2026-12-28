// PKGPATH: gno.land/r/demo/boxes
package boxes

import "gno.land/p/demo/vref"

var ref = vref.Ref{B: &vref.Box{V: 1}}

func Get() vref.Doer { return ref }
