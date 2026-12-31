// PKGPATH: gno.land/r/demo/oth
package oth

var X = map[string]int{"a": 1}

// @ ensures result == 1
func One() int { return 1 }
