// PKGPATH: gno.land/r/demo/bank
package bank

import "gno.land/p/demo/limits"

var l = &limits.Limits{}

func Get() *limits.Limits { return l }
