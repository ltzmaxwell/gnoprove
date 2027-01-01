// PKGPATH: gno.land/r/demo/oth
package oth

type S struct{ N int }

var SS S

var Names = []string{"a"}

// @ ensures result == 1
func One() int { return 1 }
