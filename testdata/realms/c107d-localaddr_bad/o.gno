// PKGPATH: gno.land/r/gnoprove/realms/c107dlocaladdrbado
// The other realm: a pointer to its own package variable.
package c107dlocaladdrbado

type B struct{ N int }

var x B

func Ptr() *B { return &x }
