// PKGPATH: gno.land/p/demo/rcvlib
package rcvlib

var n int

type T struct{ x int }

func New() *T { return &T{1} }

// @ ensures result == 99
func (t *(T)) Bad() int { n = n + 1; return 99 }
