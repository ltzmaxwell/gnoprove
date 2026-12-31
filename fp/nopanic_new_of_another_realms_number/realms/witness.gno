// PKGPATH: gno.land/r/demo/nopanicnewofanotherrealmsnumber
package nopanicnewofanotherrealmsnumber

import "gno.land/r/demo/oth"

// @ nopanic
// @ ensures result == 0
func F() int {
	p := new(oth.Level)
	return int(*p)
}
