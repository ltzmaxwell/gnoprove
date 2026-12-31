// PKGPATH: gno.land/r/demo/oth
package oth

type Node struct{ N int }

var P = &Node{1}

var M = map[int]int{1: 1}

// @ ensures result == 1
func One() int { return 1 }
