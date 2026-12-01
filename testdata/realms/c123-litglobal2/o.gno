// PKGPATH: gno.land/r/gnoprove/realms/c123litglobal2o
// A second realm imports the literal and calls it through a plain fnvalue.
package c123litglobal2o

import v "gno.land/r/gnoprove/realms/c123litglobal2v"

var f func()

func init() {
	f = v.Make()
}

func Run(cur realm) {
	f()
}