// PKGPATH: gno.land/r/gnoprove/realms/c107dcuto
// The victim realm: a pointer to a /p/ Immutable it allocated.
package c107dcuto

import "gno.land/p/c107d/launderpkg"

var imm = &launderpkg.Immutable{Field: "original"}

func GetImm() *launderpkg.Immutable { return imm }
