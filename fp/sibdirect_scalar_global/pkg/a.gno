// PKGPATH: gno.land/r/sib
package sib

var x int

// @ requires x == 0
// @ ensures x == 0
func Do() { SetX() }
