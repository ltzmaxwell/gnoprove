// PKGPATH: gno.land/r/demo/oth
package oth

type S struct{ N int }

var SS S

// @ nopanic
func Get() int { return SS.N }
