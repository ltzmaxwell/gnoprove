// PKGPATH: gno.land/r/gnoprove/realms/c119autoaddrbado
// The other realm: a pointer to its own package variable of V's struct type.
package c119autoaddrbado

import v "gno.land/r/gnoprove/realms/c119autoaddrbadv"

var x v.StructB

func Ptr() *v.StructB { return &x }
