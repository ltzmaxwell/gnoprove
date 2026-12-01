// An invariant with a conjunct nothing can establish: the bank is the
// chain's, and no init can produce it. It is assumed at genesis and named on
// PREMISES; the state part, n >= 0, is still owed by the initializers.
// @ invariant owns(Bank()) && n >= 0 && ugnot(vault) >= 0
package initabstract

import "chain/banker"

// @ use "chain/banker"

var vault address

var n int

func Bump() {
	if n < 1000 {
		n = n + 1
	}
}

// @ ensures result >= 0
func Count() int {
	return n
}
