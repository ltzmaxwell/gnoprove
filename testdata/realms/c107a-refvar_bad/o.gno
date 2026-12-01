// PKGPATH: gno.land/r/gnoprove/realms/c107arefvar_bado
// The other realm: a pointer to its own package variable.
package c107arefvar_bado

var y int

func Ptr() *int { return &y }
