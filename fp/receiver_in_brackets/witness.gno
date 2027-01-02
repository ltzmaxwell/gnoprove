// PKGPATH: gno.land/r/rcvbrackets
package rcvbrackets

// @ invariant late == 5
var late int

type T struct{ n int }

func init() { late = 5 }

// @ ensures result == 5
func (t *(T)) Get() int { return late }

var v = (&T{1}).Get()

func Show() int { return v }
